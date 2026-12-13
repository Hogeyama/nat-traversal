package natts

import org.junit.Assert.*
import org.junit.Test
import java.io.ByteArrayOutputStream

class LogicTest:
  private def message(answers: (Int, Array[Byte])*): Array[Byte] =
    val out = ByteArrayOutputStream()
    def u16(n: Int) = { out.write(n >> 8); out.write(n) }
    Seq(1, 0x8180, 1, answers.size, 0, 0).foreach(u16)
    for label <- Seq("pi", "example", "com") do
      out.write(label.length); out.write(label.getBytes)
    out.write(0); u16(16); u16(1)
    for (kind, data) <- answers do
      u16(0xc00c); u16(kind); u16(1); u16(0); u16(60); u16(data.length); out.write(data)
    out.toByteArray

  private def txt(parts: String*) = 16 -> parts.toArray.flatMap(p => p.length.toByte +: p.getBytes)

  @Test def readsThePortAmongOtherRecords(): Unit =
    val m = message(5 -> Array[Byte](0), txt("v=spf1 -all"), txt("wg-port=56460"))
    assertEquals(Some(56460), TxtRecord.port(TxtRecord.texts(m)))

  @Test def joinsAStringSplitInParts(): Unit =
    assertEquals(Seq("wg-port=40640"), TxtRecord.texts(message(txt("wg-po", "rt=40640"))))

  @Test def ignoresBadPorts(): Unit =
    assertEquals(None, TxtRecord.port(Seq("wg-port=", "wg-port=0", "wg-port=65536", "kcp-port=1")))

  @Test def truncatedMessageHasNoTexts(): Unit =
    val m = message(txt("wg-port=40640"))
    for n <- 0 until m.length do assertEquals(Seq.empty, TxtRecord.texts(m.take(n)))

  @Test def looksUpAgainOnlyWhenSilent(): Unit =
    val up = 1_000_000L
    assertFalse(Follow.due(up + 5_000, up, 0, 0))
    assertTrue(Follow.due(up + 13_000, up, 0, 0))
    assertFalse(Follow.due(up + 300_000, up, up + 200_000, 0))
    assertTrue(Follow.due(up + 400_000, up, up + 200_000, 0))
    assertFalse(Follow.due(up + 400_000, up, up + 200_000, up + 390_000))
