package natts

import android.content.Context
import android.net.{ConnectivityManager, DnsResolver, Network}
import android.os.CancellationSignal
import java.io.IOException
import java.net.{Inet4Address, InetAddress}
import java.util.concurrent.{CompletableFuture, ExecutionException, Executor, TimeUnit, TimeoutException}
import scala.jdk.CollectionConverters.*

/** Looks up where natts is listening: the A record and the port in the TXT record. */
final class Endpoint(network: () => Option[Network]):
  private val direct: Executor = _.run()

  /** "address:port". Blocks for up to ten seconds; throws IOException. */
  def lookup(name: String): String =
    // Asking the network under the VPN works whatever the tunnel routes.
    val net = network().getOrElse(throw IOException("ネットワークに接続していません"))
    val address = await[java.util.List[InetAddress]](name) { (cancel, reply) =>
      DnsResolver.getInstance.query(
        net, name, DnsResolver.TYPE_A, DnsResolver.FLAG_NO_CACHE_LOOKUP, direct, cancel, reply)
    }.asScala.collectFirst { case a: Inet4Address => a.getHostAddress }
      .getOrElse(throw IOException(s"$name に A レコードがありません"))
    val answer = await[Array[Byte]](name) { (cancel, reply) =>
      DnsResolver.getInstance.rawQuery(
        net, name, DnsResolver.CLASS_IN, 16, DnsResolver.FLAG_NO_CACHE_LOOKUP, direct, cancel, reply)
    }
    val port = TxtRecord.port(TxtRecord.texts(answer))
      .getOrElse(throw IOException(s"$name に ${TxtRecord.Prefix} の TXT レコードがありません"))
    s"$address:$port"

  private def await[A](name: String)(ask: (CancellationSignal, DnsResolver.Callback[A]) => Unit): A =
    val result = CompletableFuture[A]()
    val cancel = CancellationSignal()
    ask(cancel, new DnsResolver.Callback[A]:
      def onAnswer(answer: A, rcode: Int): Unit =
        if rcode == 0 then result.complete(answer)
        else result.completeExceptionally(IOException(s"$name を引けません (rcode $rcode)"))
      def onError(error: DnsResolver.DnsException): Unit =
        result.completeExceptionally(IOException(s"$name を引けません", error))
    )
    try result.get(5, TimeUnit.SECONDS)
    catch
      case e: ExecutionException => throw e.getCause
      case _: TimeoutException =>
        cancel.cancel()
        throw IOException(s"$name の DNS 応答がありません")

object Endpoint:
  /** The default network, or the one under the VPN once the tunnel is up. */
  def underlying(context: Context): Option[Network] =
    import android.net.NetworkCapabilities.*
    val manager = context.getSystemService(classOf[ConnectivityManager])
    val usable = manager.getAllNetworks.toSeq.filter { n =>
      val c = manager.getNetworkCapabilities(n)
      c != null && c.hasCapability(NET_CAPABILITY_INTERNET) && c.hasCapability(NET_CAPABILITY_NOT_VPN)
    }
    def has(n: Network, what: Int) = manager.getNetworkCapabilities(n) match
      case null => false
      case c    => c.hasCapability(what)
    // Validated ones first, and Wi-Fi before mobile data, as Android prefers.
    usable.sortBy(n => (!has(n, NET_CAPABILITY_VALIDATED), !has(n, NET_CAPABILITY_NOT_METERED))).headOption
