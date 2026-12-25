import { listBranches } from './koolna'

export const REPO_PATTERN = /^https:\/\/[^/]+\/.+$/

export function createBranchLoader(apply: (branches: string[]) => void): (repo: string, token: string) => void {
  let latestRequest = 0
  return (repo, token) => {
    const requestId = ++latestRequest
    const trimmedRepo = repo.trim()
    if (!REPO_PATTERN.test(trimmedRepo)) {
      apply([])
      return
    }
    listBranches(trimmedRepo, token.trim() || undefined)
      .then((result) => { if (requestId === latestRequest) apply(result) })
      .catch(() => { if (requestId === latestRequest) apply([]) })
  }
}
