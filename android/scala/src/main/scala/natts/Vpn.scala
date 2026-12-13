package natts

import android.content.Context
import android.net.{ConnectivityManager, Network, NetworkCapabilities, NetworkRequest}
import android.util.Log
import com.wireguard.android.backend.{BackendException, GoBackend, Tunnel}
import com.wireguard.config.{Config, InetEndpoint, Peer}
import java.io.{BufferedReader, StringReader}
import java.util.concurrent.{Executors, TimeUnit}
import scala.util.control.NonFatal

/** What the screen shows about the tunnel. */
enum VpnState:
  case Off
  case Connecting
  case On(endpoint: String, lastHandshake: Long)
  case Failed(reason: String)

/** Keeps the tunnel up and pointed at wherever natts currently is.
  *
  * Everything that touches the tunnel runs on one thread.
  */
final class Vpn(context: Context, settings: Settings):
  @volatile private var current: VpnState = VpnState.Off
  def state: VpnState = current

  private val worker = Executors.newSingleThreadScheduledExecutor()
  private val endpoint = Endpoint(() => Endpoint.underlying(context))
  private val backend = GoBackend(context)
  private object tunnel extends Tunnel:
    def getName = "natts"
    def onStateChange(state: Tunnel.State): Unit = ()

  // Only touched on the worker thread.
  private var wanted = false
  private var target = ""
  private var upSince, lastLookup = 0L

  worker.scheduleWithFixedDelay(() => guarded(check(force = false)), 5, 5, TimeUnit.SECONDS)
  context.getSystemService(classOf[ConnectivityManager]).registerNetworkCallback(
    NetworkRequest.Builder()
      .addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
      .addCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN).build(),
    new ConnectivityManager.NetworkCallback:
      override def onAvailable(network: Network): Unit = recheck(),
  )

  def connect(): Unit =
    current = VpnState.Connecting
    worker.execute { () =>
      wanted = true
      guarded(check(force = true))
    }

  def disconnect(): Unit = worker.execute { () =>
    wanted = false
    try backend.setState(tunnel, Tunnel.State.DOWN, null)
    catch case NonFatal(e) => Log.w("natts", "tunnel did not stop", e)
    current = VpnState.Off
  }

  /** Look the endpoint up now, for instance because the Pi does not answer. */
  def recheck(): Unit = worker.execute(() => guarded(check(force = true)))

  private def guarded(work: => Unit): Unit =
    try work
    catch
      case e: BackendException if e.getReason == BackendException.Reason.VPN_NOT_AUTHORIZED =>
        // Another VPN took over, or consent was withdrawn: do not fight it.
        wanted = false
        current = VpnState.Failed("VPN の使用が許可されていません")
      case NonFatal(e) =>
        Log.w("natts", "tunnel check failed", e)
        if !isUp then current = VpnState.Failed(Option(e.getMessage).getOrElse(e.toString))

  private def isUp = backend.getState(tunnel) == Tunnel.State.UP

  private def check(force: Boolean): Unit = if wanted then
    val now = System.currentTimeMillis
    val up = isUp
    val shaken = if up then lastHandshake else 0L
    if up then current = VpnState.On(target, shaken)
    if force || (if up then Follow.due(now, upSince, shaken, lastLookup)
                 else now - lastLookup >= Follow.RetryMillis)
    then
      lastLookup = now
      val found = endpoint.lookup(settings.name)
      if !up || found != target then
        Log.i("natts", s"endpoint: $target -> $found")
        backend.setState(tunnel, Tunnel.State.UP, pointedAt(found))
        target = found
        upSince = System.currentTimeMillis
        current = VpnState.On(target, 0)

  private def lastHandshake: Long =
    val stats = backend.getStatistics(tunnel)
    stats.peers.iterator.map(stats.peer(_).latestHandshakeEpochMillis).maxOption.getOrElse(0L)

  /** The saved configuration with its endpoint replaced. */
  private def pointedAt(address: String): Config =
    val saved = Vpn.parse(settings.config)
    val old = saved.getPeers.get(0)
    val peer = Peer.Builder()
      .setPublicKey(old.getPublicKey)
      .addAllowedIps(old.getAllowedIps)
      .setEndpoint(InetEndpoint.parse(address))
      // Keeps the phone's own NAT open, and makes a silent tunnel noticeable.
      .setPersistentKeepalive(old.getPersistentKeepalive.map(_.intValue).orElse(25))
    old.getPreSharedKey.ifPresent(k => peer.setPreSharedKey(k))
    Config.Builder().setInterface(saved.getInterface).addPeer(peer.build()).build()

object Vpn:
  /** Parses a wg-quick configuration with exactly one peer. */
  def parse(text: String): Config =
    val config = Config.parse(BufferedReader(StringReader(text)))
    require(config.getPeers.size == 1, "[Peer] は 1 つだけにしてください")
    config
