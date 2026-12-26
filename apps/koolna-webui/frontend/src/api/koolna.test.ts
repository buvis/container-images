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

  const posted = ['/api/branches', expect.objectContaining({ method: 'POST' })]

  it('returns the branches of the POST response in order', async () => {
    const branches = ['master', 'feature/master', 'release/1.0']
    const fetchStub = stubFetch(JSON.stringify(branches))

    await expect(listBranches('https://github.com/o/r', 'tok')).resolves.toEqual(branches)
    expect(fetchStub.mock.calls).toEqual([posted])
  })

  it('rejects with the status and server error of the POST response', async () => {
    const fetchStub = stubFetch(JSON.stringify({ error: 'repo not found' }), 404)

    await expect(listBranches('https://github.com/o/r')).rejects.toThrow('Request failed (404): repo not found')
    expect(fetchStub.mock.calls).toEqual([posted])
  })
})
