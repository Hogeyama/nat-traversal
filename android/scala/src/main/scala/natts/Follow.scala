package natts

/** Decides when a connected tunnel should look its endpoint up again. */
object Follow:
  /** WireGuard gives up on a session after 180 seconds without a handshake. */
  val SessionMillis = 180_000L
  /** A first handshake takes one round trip; this allows for a few retries. */
  val FirstHandshakeMillis = 12_000L
  /** The TTL of the records, so asking sooner brings nothing new. */
  val RetryMillis = 60_000L

  /** All times are epoch milliseconds; lastHandshake is 0 if there was none. */
  def due(now: Long, upSince: Long, lastHandshake: Long, lastLookup: Long): Boolean =
    val silent =
      if lastHandshake == 0 then now - upSince > FirstHandshakeMillis
      else now - lastHandshake > SessionMillis
    silent && now - lastLookup >= RetryMillis
