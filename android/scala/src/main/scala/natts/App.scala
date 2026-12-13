package natts

import android.app.Application

/** Owns the tunnel, which outlives the screen. */
final class App extends Application:
  private var parts: Option[(Settings, Vpn)] = None
  def settings: Settings = parts.get._1
  def vpn: Vpn = parts.get._2

  // An update outlives the screen too. Both run on the main thread.
  var updating = false
  var updateError: Option[String] = None
  def updateEnded(error: Option[String]): Unit =
    updating = false
    updateError = error

  override def onCreate(): Unit =
    super.onCreate()
    val settings = Settings(this)
    parts = Some((settings, Vpn(this, settings)))
