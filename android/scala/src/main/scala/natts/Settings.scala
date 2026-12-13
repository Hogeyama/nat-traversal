package natts

import android.content.Context

/** The WireGuard configuration and DNS name, in the app's private storage. */
final class Settings(context: Context):
  private val store = context.getSharedPreferences("settings", Context.MODE_PRIVATE)

  def name: String = store.getString("name", "")
  def config: String = store.getString("config", "")
  def complete: Boolean = name.nonEmpty && config.nonEmpty

  def save(name: String, config: String): Unit =
    store.edit().putString("name", name).putString("config", config).apply()
