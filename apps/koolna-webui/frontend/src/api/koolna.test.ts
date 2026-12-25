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
  ])('posts $name as JSON, keeping them out of the URL', async ({ repo, token, body }) => {
    const fetchStub = stubFetch('[]')

    await listBranches(repo, token)

    expect(fetchStub).toHaveBeenCalledTimes(1)
    const [url, init] = fetchStub.mock.calls[0]
    expect(url).toBe('/api/branches')
    expect(init?.method).toBe('POST')
    expect(new Headers(init?.headers).get('Content-Type')).toBe('application/json')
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

  it.each([
    { status: 400, error: 'repo is required' },
    { status: 502, error: 'git host rejected the token' },
  ])('rejects with the status and server error on a $status response', async ({ status, error }) => {
    stubFetch(JSON.stringify({ error }), status)

    await expect(listBranches('https://github.com/o/r', 'tok')).rejects.toThrow(
      `Request failed (${status}): ${error}`,
    )
  })

  it('rejects when the network request fails', async () => {
    vi.stubGlobal('fetch', vi.fn<typeof fetch>().mockRejectedValue(new TypeError('connection refused')))

    await expect(listBranches('https://github.com/o/r')).rejects.toThrow('connection refused')
  })
})
