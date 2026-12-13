package natts

import android.app.Application

/** Owns the tunnel, which outlives the screen. */
final class App extends Application:
  private var parts: Option[(Settings, Vpn)] = None
  def settings: Settings = parts.get._1
  def vpn: Vpn = parts.get._2

  override def onCreate(): Unit =
    super.onCreate()
    val settings = Settings(this)
    parts = Some((settings, Vpn(this, settings)))
