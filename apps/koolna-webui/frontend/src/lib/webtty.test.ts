import { afterEach, describe, expect, it, vi } from 'vitest'
import { RawTerminal } from './webtty'

class FakeWebSocket {
  static instances: FakeWebSocket[] = []
  url: string
  readyState = 0
  binaryType = 'blob'
  onopen: ((ev: unknown) => void) | null = null
  onmessage: ((ev: { data: unknown }) => void) | null = null
  onclose: ((ev: unknown) => void) | null = null
  onerror: ((ev: unknown) => void) | null = null

  constructor(url: string) {
    this.url = url
    FakeWebSocket.instances.push(this)
  }

  send(_data: unknown) {}

  close() {
    this.readyState = 3
  }
}

function openTerminal() {
  FakeWebSocket.instances = []
  vi.stubGlobal('WebSocket', FakeWebSocket)
  const received: Uint8Array[] = []
  const term = new RawTerminal(
    'wss://koolna.example.com/terminal/one?x=1',
    {
      onData: (bytes: Uint8Array) => {
        received.push(bytes)
      },
      onStatus: () => {},
    },
    { cols: 80, rows: 24 },
  )
  term.open()
  const ws = FakeWebSocket.instances[FakeWebSocket.instances.length - 1]
  return { term, ws, received }
}

function utf8(text: string): number[] {
  return Array.from(new TextEncoder().encode(text))
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('RawTerminal string frames', () => {
  it('passes a server error frame to onData as the UTF-8 bytes of the whole string', () => {
    const payload = '{"error":"exec failed: pod not found"}'
    const { term, ws, received } = openTerminal()

    expect(ws.url).toBe('wss://koolna.example.com/terminal/one?x=1')
    ws.onmessage?.({ data: payload })
    term.close()

    expect(received).toHaveLength(1)
    expect(received[0]).toBeInstanceOf(Uint8Array)
    expect(Array.from(received[0])).toEqual(utf8(payload))
    expect(received[0].length).toBe(payload.length)
  })

  it('encodes multi-byte characters as UTF-8 bytes, not one byte per UTF-16 unit', () => {
    const payload = '{"error":"café € pod"}'
    const { term, ws, received } = openTerminal()

    ws.onmessage?.({ data: payload })
    term.close()

    expect(received).toHaveLength(1)
    expect(Array.from(received[0])).toEqual(utf8(payload))
    expect(received[0].length).toBe(25)
    expect(received[0].length).toBeGreaterThan(payload.length)
  })

  it('keeps each string frame separate, in arrival order, with no bytes from earlier frames', () => {
    const first = '{"error":"exec failed: pod not found"}'
    const second = '{"error":"git host rejected the token"}'
    const { term, ws, received } = openTerminal()

    ws.onmessage?.({ data: first })
    ws.onmessage?.({ data: second })
    term.close()

    expect(received).toHaveLength(2)
    expect(Array.from(received[0])).toEqual(utf8(first))
    expect(Array.from(received[1])).toEqual(utf8(second))
    expect(Array.from(received[1])).not.toEqual(utf8(first))
  })

  it('delivers an empty string frame to onData as zero bytes', () => {
    const { term, ws, received } = openTerminal()

    ws.onmessage?.({ data: '' })
    term.close()

    expect(received).toHaveLength(1)
    expect(received[0]).toBeInstanceOf(Uint8Array)
    expect(received[0].length).toBe(0)
  })
})
