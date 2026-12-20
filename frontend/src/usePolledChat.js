import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { api } from './api.js'

const POLL_MS = 3000

// Shared by the User chat and the Handler chat, so both get new messages the
// same way: every few seconds ask for messages with seq > the last one we
// have. seq is per conversation and assigned in order by the database, so
// nothing is skipped or shown twice.
//
// messagesPath: e.g. "/conversations/<id>/messages" (User) or
//               "/handler/conversations/<id>/messages" (Handler).
// initial:      optional { conversation, messages } we already have.
export function usePolledChat(messagesPath, initial) {
  const [conv, setConv] = useState(initial?.conversation ?? null)
  const [messages, setMessages] = useState(initial?.messages ?? [])
  const [loadError, setLoadError] = useState('')
  const [offline, setOffline] = useState(false)
  const lastSeq = useRef(initial?.messages.at(-1)?.seq ?? 0)
  const pollNow = useRef(() => {})

  // Add messages we don't have yet, in seq order. A message can arrive twice
  // (our own POST reply, then a poll), so seq decides.
  const merge = useCallback((incoming) => {
    if (incoming.length === 0) return
    setMessages((prev) => {
      const have = new Set(prev.map((m) => m.seq))
      const fresh = incoming.filter((m) => !have.has(m.seq))
      if (fresh.length === 0) return prev
      return [...prev, ...fresh].sort((a, b) => a.seq - b.seq)
    })
    lastSeq.current = Math.max(lastSeq.current, ...incoming.map((m) => m.seq))
  }, [])

  useEffect(() => {
    let stopped = false
    let timer = null
    let inFlight = false

    async function poll() {
      if (stopped || inFlight) return
      inFlight = true
      clearTimeout(timer)
      try {
        // has_more: the server sends at most 200 per call; keep reading.
        let more = true
        while (more && !stopped) {
          const d = await api(`${messagesPath}?after_seq=${lastSeq.current}`)
          if (stopped) return
          setConv(d.conversation)
          merge(d.messages)
          more = d.has_more
        }
        setOffline(false)
      } catch (err) {
        if (err.status === 404) {
          setLoadError(err.message)
          stopped = true
          return
        }
        setOffline(true) // keep trying quietly
      } finally {
        inFlight = false
      }
      // Don't poll from a hidden tab; catch up when it's shown again.
      if (!stopped && !document.hidden) timer = setTimeout(poll, POLL_MS)
    }

    function onVisible() {
      if (!document.hidden) poll()
    }

    pollNow.current = poll
    poll()
    document.addEventListener('visibilitychange', onVisible)
    return () => {
      stopped = true
      clearTimeout(timer)
      document.removeEventListener('visibilitychange', onVisible)
    }
  }, [messagesPath, merge])

  const refresh = useCallback(() => pollNow.current(), [])

  return { conv, setConv, messages, merge, loadError, offline, refresh }
}

// Follow new messages only if the reader is already at the bottom, so
// someone reading older messages isn't yanked down. Returns a function to
// call when the reader sends a message (always jump to it).
export function useStickToBottom(count) {
  const stick = useRef(true)

  useEffect(() => {
    const onScroll = () => {
      stick.current = window.innerHeight + window.scrollY >= document.documentElement.scrollHeight - 150
    }
    window.addEventListener('scroll', onScroll, { passive: true })
    return () => window.removeEventListener('scroll', onScroll)
  }, [])

  // Scroll the whole page to its end, so the newest message sits just
  // above the sticky composer instead of hidden under it.
  useLayoutEffect(() => {
    if (stick.current) window.scrollTo(0, document.documentElement.scrollHeight)
  }, [count])

  return useCallback(() => {
    stick.current = true
  }, [])
}
