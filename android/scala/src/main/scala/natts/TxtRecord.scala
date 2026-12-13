package natts

import java.nio.charset.StandardCharsets.UTF_8

/** Reads the WireGuard port that natts publishes as a TXT record. */
object TxtRecord:
  val Prefix = "wg-port="

  def port(texts: Seq[String]): Option[Int] =
    texts
      .filter(_.startsWith(Prefix))
      .flatMap(_.stripPrefix(Prefix).toIntOption)
      .find(p => p > 0 && p < 65536)

  /** The TXT strings in a raw DNS response. A malformed response has none. */
  def texts(message: Array[Byte]): Seq[String] =
    try parse(message)
    catch case _: IndexOutOfBoundsException => Seq.empty

  private def parse(m: Array[Byte]): Seq[String] =
    def u8(at: Int) = m(at) & 0xff
    def u16(at: Int) = u8(at) << 8 | u8(at + 1)

    // A name ends at a zero byte, or at a two-byte pointer to the rest of it.
    def skipName(at: Int): Int = u8(at) match
      case 0              => at + 1
      case n if n >= 0xc0 => at + 2
      case n              => skipName(at + 1 + n)

    def strings(at: Int, end: Int): String =
      val out = java.io.ByteArrayOutputStream()
      var i = at
      while i < end do
        out.write(m, i + 1, u8(i))
        i += 1 + u8(i)
      String(out.toByteArray, UTF_8)

    var at = 12
    for _ <- 0 until u16(4) do at = skipName(at) + 4
    val found = Seq.newBuilder[String]
    for _ <- 0 until u16(6) do
      at = skipName(at)
      val (kind, length) = (u16(at), u16(at + 8))
      at += 10
      if kind == 16 then found += strings(at, at + length)
      at += length
    found.result()
