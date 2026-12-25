import { describe, expect, it, vi } from 'vitest'
import { listBranches } from './koolna'

function stubFetch(body: string, status = 200) {
  const fetchStub = vi.fn<typeof fetch>().mockResolvedValue(new Response(body, { status }))
  vi.stubGlobal('fetch', fetchStub)
  return fetchStub
}

describe('listBranches', () => {
  it.each([
    {
      name: 'the repo and the token',
      repo: 'https://github.com/o/r',
      token: 'tok',
      body: '{"repo":"https://github.com/o/r","token":"tok"}',
    },
    {
      name: 'a different repo and token with URL-special characters unescaped',
      repo: 'https://git.example.com/team/r-two?a=1&b=2',
      token: 'tok+2/&=%',
      body: '{"repo":"https://git.example.com/team/r-two?a=1&b=2","token":"tok+2/&=%"}',
    },
    {
      name: 'a token with spaces, a double quote and a backslash, unchanged',
      repo: 'https://github.com/o/r',
      token: ' to"k \\ en ',
      body: JSON.stringify({ repo: 'https://github.com/o/r', token: ' to"k \\ en ' }),
    },
    {
      name: 'only the repo when no token is given',
      repo: 'https://github.com/o/r',
      token: undefined,
      body: '{"repo":"https://github.com/o/r"}',
    },
    {
      name: 'only the repo when the token is empty',
      repo: 'https://github.com/o/r-two',
      token: '',
      body: '{"repo":"https://github.com/o/r-two"}',
    },
  ])('posts $name as JSON, only in the body', async ({ repo, token, body }) => {
    const fetchStub = stubFetch('[]')

    await listBranches(repo, token)

    expect(fetchStub).toHaveBeenCalledTimes(1)
    const [url, init] = fetchStub.mock.calls[0]
    expect(url).toBe('/api/branches')
    expect(init?.method).toBe('POST')
    expect([...new Headers(init?.headers)]).toEqual([['content-type', 'application/json']])
    expect(init?.body).toBe(body)
  })

  it.each([
    { branches: ['master', 'feature/master', 'release/1.0'] },
    { branches: ['develop'] },
    { branches: [] },
  ])('returns every branch from the response in order: $branches', async ({ branches }) => {
    stubFetch(JSON.stringify(branches))

    await expect(listBranches('https://github.com/o/r', 'tok')).resolves.toEqual(branches)
  })

  it.each([{ token: 'tok' }, { token: undefined }])(
    'returns a long unsorted list complete and in order for another repo (token: $token)',
    async ({ token }) => {
      const branches = Array.from({ length: 150 }, (_, i) => `feature/${(i * 37) % 150}`)
      stubFetch(JSON.stringify(branches))

      await expect(listBranches('https://git.example.com/team/r-two', token)).resolves.toEqual(branches)
    },
  )

  it.each([
    { status: 400, token: 'tok', error: 'repo is required' },
    { status: 502, token: 'tok', error: 'git host rejected the token' },
    { status: 500, token: 'tok', error: 'internal error' },
    { status: 400, token: undefined, error: 'repo is invalid' },
    { status: 404, token: undefined, error: 'repo not found' },
  ])(
    'rejects with the status and server error on a $status response (token: $token)',
    async ({ status, token, error }) => {
      stubFetch(JSON.stringify({ error }), status)

      await expect(listBranches('https://github.com/o/r', token)).rejects.toThrow(
        `Request failed (${status}): ${error}`,
      )
    },
  )

  it.each([{ token: 'tok' }, { token: undefined }])(
    'rejects with the status when the error body is not JSON (token: $token)',
    async ({ token }) => {
      stubFetch('<html>Service Unavailable</html>', 503)

      await expect(listBranches('https://github.com/o/r', token)).rejects.toThrow('Request failed (503)')
    },
  )

  it.each([{ token: 'tok' }, { token: undefined }])(
    'rejects when a successful response is malformed JSON (token: $token)',
    async ({ token }) => {
      stubFetch('["master",')

      await expect(listBranches('https://github.com/o/r', token)).rejects.toThrow(
        'Unable to parse JSON response',
      )
    },
  )

  it.each([{ token: 'tok' }, { token: undefined }])(
    'rejects when the network request fails (token: $token)',
    async ({ token }) => {
      vi.stubGlobal('fetch', vi.fn<typeof fetch>().mockRejectedValue(new TypeError('connection refused')))

      await expect(listBranches('https://github.com/o/r', token)).rejects.toThrow('connection refused')
    },
  )
})
