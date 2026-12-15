package natts

import java.io.{IOException, OutputStream}
import java.net.{HttpURLConnection, URI}
import java.nio.charset.StandardCharsets.UTF_8
import org.json.{JSONException, JSONObject}
import scala.io.Source

/** A running Remote Control; stopsIn is in seconds. */
final case class Service(name: String, busy: Int, idle: Int, stopsIn: Option[Int]):
  def describe: String =
    val parts = Seq(busy -> "作業中", idle -> "待機中").collect { case (n, what) if n > 0 => s"$what $n" }
    val sessions = if parts.isEmpty then "セッションなし" else parts.mkString("、")
    stopsIn.fold(sessions)(s => s"$sessions（使わなければ約 ${(s + 59) / 60} 分後に終了）")

/** Which OS of the PC's dual boot is running. */
enum Os(val label: String):
  case NixOS extends Os("NixOS")
  case Windows extends Os("Windows")
  def other: Os = if this == NixOS then Windows else NixOS

/** What runs on the PC. os is None when the PC is too old to say. */
final case class Listing(os: Option[Os], running: Seq[Service])

/** The wake page on the Pi (nix-config, raspi/wake). Every call blocks. */
object Pc:
  private val Base = "http://10.8.0.1:8080"
  val Dirs = Seq("nix-config", "repo")

  /** The Pi answered, but with an error it explains. */
  final class Refused(message: String) extends IOException(message)

  def ready(): Boolean = call("/status", None, 5).getBoolean("ready")
  def wake(): Unit = call("/wake", Some(JSONObject()), 10)

  def list(): Listing =
    val reply = call("/list", None, 120)
    val running = reply.getJSONArray("running")
    val os = reply.optString("os") match
      case "nixos"   => Some(Os.NixOS)
      case "windows" => Some(Os.Windows)
      case _         => None
    Listing(os, (0 until running.length).map(running.getJSONObject).map { s =>
      Service(s.getString("name"), s.getInt("busy"), s.getInt("idle"),
        if s.isNull("stops_in") then None else Some(s.getDouble("stops_in").toInt))
    })

  def stop(dir: String): Unit = call("/stop", Some(JSONObject().put("dir", dir)), 120)

  /** Both return at once; the PC acts a few seconds later. */
  def powerOff(): Unit = power("poweroff")
  /** Reboots into the other OS. */
  def switchOs(): Unit = power("switch-os")
  private def power(action: String): Unit = call("/power", Some(JSONObject().put("action", action)), 120)

  /** Returns the claude.ai address to open. */
  def start(dir: String, code: String): String =
    val url = call("/start", Some(JSONObject().put("dir", dir).put("code", code)), 90).getString("url")
    if url.startsWith("https://claude.ai/code") then url
    else throw IOException("想定外の URL が返りました")

  /** The version code of the app on the Pi, if there is one. */
  def appVersion(): Option[Long] =
    val reply = call("/app", None, 10)
    if reply.isNull("version") then None else Some(reply.getLong("version"))

  def download(out: OutputStream): Unit =
    val c = open("/natts.apk", 30)
    try
      if c.getResponseCode != 200 then throw Refused(s"アプリを取得できません (HTTP ${c.getResponseCode})")
      val in = c.getInputStream
      val buffer = new Array[Byte](1 << 16)
      Iterator.continually(in.read(buffer)).takeWhile(_ >= 0).foreach(out.write(buffer, 0, _))
    finally c.disconnect()

  private def open(path: String, seconds: Int): HttpURLConnection =
    val c = URI(Base + path).toURL.openConnection().asInstanceOf[HttpURLConnection]
    c.setConnectTimeout(5000)
    c.setReadTimeout(seconds * 1000)
    c

  private def call(path: String, body: Option[JSONObject], seconds: Int): JSONObject =
    val c = open(path, seconds)
    try
      for json <- body do
        c.setRequestMethod("POST")
        // The page refuses a POST without its own origin.
        c.setRequestProperty("Origin", Base)
        c.setRequestProperty("Content-Type", "application/json")
        c.setDoOutput(true)
        c.getOutputStream.write(json.toString.getBytes(UTF_8))
      val ok = c.getResponseCode == 200
      val stream = if ok then c.getInputStream else c.getErrorStream
      val reply = JSONObject(Source.fromInputStream(stream, "UTF-8").mkString)
      if ok then reply else throw Refused(reply.optString("error", s"HTTP ${c.getResponseCode}"))
    catch case e: JSONException => throw IOException("Pi の応答を読めません", e)
    finally c.disconnect()
