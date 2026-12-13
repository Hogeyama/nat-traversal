package natts

import android.app.PendingIntent
import android.content.{BroadcastReceiver, Context, Intent}
import android.content.pm.PackageInstaller
import android.os.Build
import scala.util.control.NonFatal

/** Replaces this app with the one on the Pi. */
object Updater:
  /** The version code of the running app. */
  def installed(context: Context): Long =
    context.getPackageManager.getPackageInfo(context.getPackageName, 0).getLongVersionCode

  /** Downloads the app and asks Android to install it. Blocks; InstallResult hears the rest.
    *
    * Android only accepts an update signed with the same key.
    */
  def install(context: Context): Unit =
    val installer = context.getPackageManager.getPackageInstaller
    installer.getMySessions.forEach(s => installer.abandonSession(s.getSessionId))
    val params = PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL)
    params.setAppPackageName(context.getPackageName)
    val id = installer.createSession(params)
    val session = installer.openSession(id)
    try
      val out = session.openWrite("natts", 0, -1)
      try
        Pc.download(out)
        session.fsync(out)
      finally out.close()
      // Mutable, because Android adds the outcome to the intent.
      val mutable = if Build.VERSION.SDK_INT >= 31 then PendingIntent.FLAG_MUTABLE else 0
      val result = PendingIntent.getBroadcast(context, id, Intent(context, classOf[InstallResult]),
        mutable | PendingIntent.FLAG_UPDATE_CURRENT)
      session.commit(result.getIntentSender)
    catch case NonFatal(e) =>
      session.abandon()
      throw e
    finally session.close()

/** Hears how an installation goes. After a success the app is no longer running. */
final class InstallResult extends BroadcastReceiver:
  override def onReceive(context: Context, intent: Intent): Unit =
    val app = context.getApplicationContext.asInstanceOf[App]
    intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE) match
      case PackageInstaller.STATUS_PENDING_USER_ACTION =>
        val confirm = intent.getParcelableExtra[Intent](Intent.EXTRA_INTENT)
        context.startActivity(confirm.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
      case PackageInstaller.STATUS_SUCCESS | PackageInstaller.STATUS_FAILURE_ABORTED =>
        app.updateEnded(None)
      case status =>
        val why = Option(intent.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE))
        app.updateEnded(Some(s"更新できませんでした: ${why.getOrElse(status.toString)}"))
