import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createBranchLoader, REPO_PATTERN } from './branchLoader'
import { listBranches } from './koolna'

vi.mock('./koolna', () => ({ listBranches: vi.fn() }))

const listStub = vi.mocked(listBranches)

const REPO = 'https://github.com/o/r'
const OTHER_REPO = 'https://git.example.com/team/r-two'

/** Makes the next listBranches call return a promise that the test settles by hand. */
function nextListing() {
  let resolve!: (branches: string[]) => void
  let reject!: (error: Error) => void
  const promise = new Promise<string[]>((res, rej) => {
    resolve = res
    reject = rej
  })
  listStub.mockReturnValueOnce(promise)
  return { resolve, reject }
}

type Listing = ReturnType<typeof nextListing>

const flush = () => new Promise<void>((done) => setTimeout(done, 0))

function setup() {
  const apply = vi.fn<(branches: string[]) => void>()
  return { apply, load: createBranchLoader(apply) }
}

beforeEach(() => {
  listStub.mockReset()
})

describe('createBranchLoader hand-off', () => {
  it.each([
    { repo: REPO, token: 'tok', sentRepo: REPO, sentToken: 'tok' },
    { repo: `  ${OTHER_REPO}\n`, token: '\t tok two  ', sentRepo: OTHER_REPO, sentToken: 'tok two' },
    { repo: ` ${REPO} `, token: '', sentRepo: REPO, sentToken: undefined },
    { repo: OTHER_REPO, token: ' \t\n ', sentRepo: OTHER_REPO, sentToken: undefined },
    { repo: 'https://h/x', token: 'k', sentRepo: 'https://h/x', sentToken: 'k' },
  ])('lists with trimmed repo and token for "$repo" / "$token"', async ({ repo, token, sentRepo, sentToken }) => {
    nextListing().resolve([])
    const { load } = setup()

    load(repo, token)
    await flush()

    expect(listStub.mock.calls).toEqual([[sentRepo, sentToken]])
  })

  it.each([
    { branches: ['master', 'feature/master', 'release/1.0'] },
    { branches: ['develop'] },
    { branches: [] },
  ])('applies the whole listing in order: $branches', async ({ branches }) => {
    nextListing().resolve(branches)
    const { apply, load } = setup()

    load(REPO, 'tok')
    await flush()

    expect(apply.mock.calls).toEqual([[branches]])
  })

  it('clears the branches when the listing fails', async () => {
    const listing = nextListing()
    const { apply, load } = setup()

    load(REPO, 'tok')
    listing.reject(new Error('Request failed (502)'))
    await flush()

    expect(apply.mock.calls).toEqual([[[]]])
  })
})

describe('createBranchLoader invalid repo', () => {
  it.each([
    '',
    '   ',
    'https://',
    'https://github.com',
    'https://github.com/',
    '  https://github.com/  ',
    'https:///o/r',
    'http://github.com/o/r',
    'git+https://github.com/o/r',
    'see https://github.com/o/r',
    'git@github.com:o/r',
  ])('clears the branches at once and lists nothing for "%s"', (repo) => {
    const { apply, load } = setup()

    load(repo, 'tok')

    expect(apply.mock.calls).toEqual([[[]]])
    expect(listStub).not.toHaveBeenCalled()
    expect(REPO_PATTERN.test(repo.trim())).toBe(false)
  })

  it.each([REPO, OTHER_REPO, 'https://h/x'])('accepts "%s" as a repo URL', (repo) => {
    expect(REPO_PATTERN.test(repo)).toBe(true)
  })

  it.each([
    { outcome: 'resolves', settle: (l: Listing) => l.resolve(['stale-a', 'stale-b']) },
    { outcome: 'rejects', settle: (l: Listing) => l.reject(new Error('stale')) },
  ])('ignores an in-flight listing that $outcome after the repo became invalid', async ({ settle }) => {
    const listing = nextListing()
    const { apply, load } = setup()

    load(REPO, 'tok')
    load('https://github.com/', 'tok')
    settle(listing)
    await flush()

    expect(apply.mock.calls).toEqual([[[]]])
  })

  it('applies a new listing after an invalid repo', async () => {
    const { apply, load } = setup()

    load('nope', '')
    nextListing().resolve(['develop', 'master'])
    load(REPO, '')
    await flush()

    expect(apply.mock.calls).toEqual([[[]], [['develop', 'master']]])
  })
})

const succeed = (name: string) => ({
  outcome: 'success',
  settle: (l: Listing) => l.resolve([name, `${name}-2`]),
  applied: [name, `${name}-2`],
})

const fail = () => ({
  outcome: 'failure',
  settle: (l: Listing) => l.reject(new Error('boom')),
  applied: [] as string[],
})

const PAIRS = [
  { older: succeed('old'), newer: succeed('new') },
  { older: succeed('old'), newer: fail() },
  { older: fail(), newer: succeed('new') },
  { older: fail(), newer: fail() },
]

describe('createBranchLoader stale listings', () => {
  it.each(PAIRS)(
    'keeps the newer $newer.outcome when the older $older.outcome arrives after it',
    async ({ older, newer }) => {
      const first = nextListing()
      const second = nextListing()
      const { apply, load } = setup()

      load(REPO, 'tok')
      load(OTHER_REPO, 'tok')
      newer.settle(second)
      await flush()
      older.settle(first)
      await flush()

      expect(apply.mock.calls).toEqual([[newer.applied]])
    },
  )

  it.each(PAIRS)(
    'skips the older $older.outcome that arrives before the newer $newer.outcome',
    async ({ older, newer }) => {
      const first = nextListing()
      const second = nextListing()
      const { apply, load } = setup()

      load(REPO, 'tok')
      load(OTHER_REPO, 'tok')
      older.settle(first)
      await flush()
      expect(apply).not.toHaveBeenCalled()
      newer.settle(second)
      await flush()

      expect(apply.mock.calls).toEqual([[newer.applied]])
    },
  )

  it('applies only the last of three loads of the same repo resolving in reverse order', async () => {
    const listings = [nextListing(), nextListing(), nextListing()]
    const { apply, load } = setup()

    load(REPO, 'a')
    load(REPO, 'b')
    load(REPO, 'c')
    for (const [index, listing] of [...listings.entries()].reverse()) {
      listing.resolve([`branch-${index}`])
      await flush()
    }

    expect(apply.mock.calls).toEqual([[['branch-2']]])
  })

  it('does not let one loader make another loader stale', async () => {
    const first = nextListing()
    const second = nextListing()
    const one = setup()
    const two = setup()

    one.load(REPO, 'tok')
    two.load(OTHER_REPO, 'tok')
    second.resolve(['two'])
    first.resolve(['one'])
    await flush()

    expect(one.apply.mock.calls).toEqual([[['one']]])
    expect(two.apply.mock.calls).toEqual([[['two']]])
  })
})
