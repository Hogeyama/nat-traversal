package natts

import android.app.{Activity, AlertDialog}
import android.content.Intent
import android.net.{Uri, VpnService}
import android.os.{Bundle, Handler, Looper}
import android.text.{InputFilter, InputType}
import android.view.{View, ViewGroup}
import android.widget.*
import java.util.concurrent.Executors
import scala.util.{Failure, Success, Try}

final class MainActivity extends Activity:
  private val ConsentRequest = 1
  private val ui = Handler(Looper.getMainLooper)
  private val background = Executors.newCachedThreadPool()
  private def app = getApplication.asInstanceOf[App]

  // Filled by build(), before anything can use them.
  private var tunnelText, pcText, listNote, message: TextView = null
  private var connectButton, wakeButton, startButton, openButton: Button = null
  private var pcSection, readySection, list: LinearLayout = null
  private var dir: Spinner = null
  private var code: EditText = null

  private var visible, ready, asking, listing, starting = false
  private var wokenAt, listedAt = 0L
  private var misses = 0
  private var stopping = Set.empty[String]

  override def onCreate(saved: Bundle): Unit =
    super.onCreate(saved)
    setContentView(build())
    if !app.settings.complete then editSettings()

  override def onStart(): Unit =
    super.onStart()
    visible = true
    tick()

  override def onStop(): Unit =
    visible = false
    ui.removeCallbacksAndMessages(null)
    super.onStop()

  override def onDestroy(): Unit =
    background.shutdown()
    super.onDestroy()

  // Layout

  private def dp(n: Int) = (n * getResources.getDisplayMetrics.density).toInt

  private def column(children: View*): LinearLayout =
    val box = LinearLayout(this)
    box.setOrientation(LinearLayout.VERTICAL)
    children.foreach(box.addView(_, LinearLayout.LayoutParams(-1, -2)))
    box

  private def label(text: String, size: Int = 16): TextView =
    val view = TextView(this)
    view.setText(text)
    view.setTextSize(size.toFloat)
    view.setPadding(0, dp(6), 0, dp(6))
    view

  private def button(text: String)(onClick: => Unit): Button =
    val view = Button(this)
    view.setText(text)
    view.setAllCaps(false)
    view.setOnClickListener(_ => onClick)
    view

  private def show(view: View, shown: Boolean): Unit =
    view.setVisibility(if shown then View.VISIBLE else View.GONE)

  private def build(): View =
    tunnelText = label("")
    connectButton = button("接続")(toggle())
    pcText = label("PC: 確認中")
    wakeButton = button("PC の電源を入れる")(wake())
    listNote = label("確認中")
    list = column()
    dir = Spinner(this)
    dir.setAdapter(ArrayAdapter(this, android.R.layout.simple_spinner_dropdown_item, Pc.Dirs.toArray))
    code = EditText(this)
    code.setHint("認証アプリの 6 桁コード")
    code.setInputType(InputType.TYPE_CLASS_NUMBER)
    code.setFilters(Array[InputFilter](InputFilter.LengthFilter(6)))
    startButton = button("起動")(start())
    message = label("")
    openButton = button("Claude を開く")(())
    show(openButton, false)
    readySection = column(
      label("起動中の Remote Control", 18), listNote, list,
      label("Remote Control を起動", 18), dir, code, startButton,
    )
    pcSection = column(label("PC", 20), pcText, wakeButton, readySection, message, openButton)

    val page = column(
      label("トンネル", 20), tunnelText, connectButton,
      button("設定")(editSettings()),
      pcSection,
    )
    page.setPadding(dp(20), dp(16), dp(20), dp(24))
    val scroll = ScrollView(this)
    scroll.setFitsSystemWindows(true)
    scroll.addView(page, ViewGroup.LayoutParams(-1, -2))
    scroll

  // Tunnel

  private def toggle(): Unit = app.vpn.state match
    case VpnState.Off | VpnState.Failed(_) =>
      if !app.settings.complete then editSettings()
      else VpnService.prepare(this) match
        case null    => app.vpn.connect()
        case consent => startActivityForResult(consent, ConsentRequest)
      render()
    case _ =>
      app.vpn.disconnect()
      ready = false

  override def onActivityResult(request: Int, result: Int, data: Intent): Unit =
    if request == ConsentRequest then
      if result == Activity.RESULT_OK then app.vpn.connect()
      else message.setText("VPN の使用が許可されませんでした")

  private def editSettings(): Unit =
    val name = EditText(this)
    name.setSingleLine(true)
    name.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_URI)
    name.setHint("pi.example.com")
    name.setText(app.settings.name)
    val config = EditText(this)
    config.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_MULTI_LINE |
      InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS | InputType.TYPE_TEXT_VARIATION_VISIBLE_PASSWORD)
    config.setMinLines(6)
    config.setHint("[Interface]\n…\n[Peer]\n…")
    config.setText(app.settings.config)
    val form = column(
      label("natts が登録する DNS 名"), name,
      label("WireGuard の設定（Endpoint は使いません）"), config,
    )
    form.setPadding(dp(20), dp(8), dp(20), 0)
    val scroll = ScrollView(this)
    scroll.addView(form)
    val dialog = AlertDialog.Builder(this).setTitle("設定").setView(scroll)
      .setPositiveButton("保存", null).setNegativeButton("やめる", null).create()
    // Set here, not in the builder, so that a mistake keeps the dialog open.
    dialog.setOnShowListener { _ =>
      dialog.getButton(-1).setOnClickListener { _ =>
        val host = name.getText.toString.trim
        if host.isEmpty then name.setError("入力してください")
        else Try(Vpn.parse(config.getText.toString)) match
          case Failure(e) => config.setError(s"読めません: ${Option(e.getMessage).getOrElse(e.toString)}")
          case Success(_) =>
            app.settings.save(host, config.getText.toString)
            dialog.dismiss()
            if app.vpn.state != VpnState.Off then message.setText("設定は次の接続から使います")
      }
    }
    dialog.show()

  // PC

  /** Runs work in the background and hands the result to the screen, if it is still there. */
  private def ask[A](work: => A)(done: Try[A] => Unit): Unit =
    background.execute { () =>
      val result = Try(work)
      runOnUiThread(() => if !isDestroyed then done(result))
    }

  private def reason(e: Throwable) = e match
    case refused: Pc.Refused => refused.getMessage
    case _                   => s"Pi に接続できません（${e.getClass.getSimpleName}）"

  private def tick(): Unit = if visible then
    render()
    if connected && !asking then
      asking = true
      ask(Pc.ready()) { result =>
        asking = false
        ready = result.getOrElse(false)
        misses = if result.isSuccess then 0 else misses + 1
        // The tunnel itself would notice only after three minutes.
        if misses == 2 then app.vpn.recheck()
        // Each listing is an SSH login, so ask less often than for the status.
        if ready && System.currentTimeMillis - listedAt > 15_000 then refresh()
        render()
      }
    ui.postDelayed(() => tick(), 3000)

  private def connected = app.vpn.state match
    case VpnState.On(_, handshake) => handshake > 0
    case _                         => false

  private def render(): Unit =
    val state = app.vpn.state
    tunnelText.setText(state match
      case VpnState.Off                => "切断中"
      case VpnState.Connecting         => "接続先を調べています…"
      case VpnState.On(endpoint, 0)    => s"$endpoint の応答を待っています…"
      case VpnState.On(endpoint, _)    => s"接続中: $endpoint"
      case VpnState.Failed(why)        => s"接続できません: $why"
    )
    connectButton.setText(state match
      case VpnState.Off | VpnState.Failed(_) => "接続"
      case _                                 => "切断"
    )
    show(pcSection, connected)
    val waking = !ready && System.currentTimeMillis - wokenAt < 120_000
    pcText.setText(
      if ready then "起動しています"
      else if misses > 0 then "Pi に接続できません"
      else if waking then "起動を待っています…"
      else "応答がありません")
    show(wakeButton, !ready)
    wakeButton.setEnabled(!waking)
    show(readySection, ready)
    startButton.setEnabled(!starting)

  private def wake(): Unit =
    message.setText("")
    ask(Pc.wake()) {
      case Success(_) => wokenAt = System.currentTimeMillis; render()
      case Failure(e) => message.setText(reason(e))
    }

  private def refresh(): Unit = if !listing then
    listing = true
    ask(Pc.list()) { result =>
      listing = false
      listedAt = System.currentTimeMillis
      list.removeAllViews()
      result match
        case Success(running) =>
          listNote.setText(if running.isEmpty then "ありません" else "")
          running.foreach(s => list.addView(row(s)))
        case Failure(e) => listNote.setText(s"一覧を取得できません: ${reason(e)}")
    }

  private def row(service: Service): View =
    val line = LinearLayout(this)
    val busy = stopping(service.name)
    val stop = button(if busy then "終了中…" else "終了")(confirmStop(service))
    stop.setEnabled(!busy)
    stop.setContentDescription(s"${service.name} を終了")
    line.addView(label(s"${service.name}\n${service.describe}"), LinearLayout.LayoutParams(0, -2, 1))
    line.addView(stop)
    line

  private def confirmStop(service: Service): Unit =
    val warning = if service.busy > 0 then s"作業中のセッションが ${service.busy} つあります。" else ""
    AlertDialog.Builder(this)
      .setMessage(s"$warning${service.name} の Remote Control を終了しますか？")
      .setNegativeButton("やめる", null)
      .setPositiveButton("終了", (_, _) => stop(service.name))
      .show()

  private def stop(name: String): Unit =
    stopping += name
    ask(Pc.stop(name)) { result =>
      stopping -= name
      message.setText(result.fold(reason, _ => s"$name を終了しました。"))
      if result.isSuccess then show(openButton, false)
      refresh()
    }
    refresh()

  private def start(): Unit =
    val digits = code.getText.toString
    if digits.length != 6 then code.setError("6 桁で入力してください")
    else
      code.setText("")
      show(openButton, false)
      message.setText("起動しています…")
      starting = true
      render()
      ask(Pc.start(dir.getSelectedItem.toString, digits)) { result =>
        starting = false
        result match
          case Success(url) =>
            message.setText("起動しました。2 時間使わないと自動で終了します。")
            openButton.setOnClickListener(_ => startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url))))
            show(openButton, true)
          case Failure(e) => message.setText(reason(e))
        render()
        refresh()
      }
