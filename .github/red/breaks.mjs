// Each break of WorkIn, made one at a time, with the one test that must fail by it.
// Usage: node breaks.mjs <shard> <shards>
import { readFileSync, writeFileSync } from 'node:fs'
import { spawnSync } from 'node:child_process'
const noTemp = 'TestWorkInUsesNoTemporaryFolder', refuses = 'TestWorkInRefusesAFolderItCannotUse'
const inRepo = 'TestWorkInInARepositoryAnswersTheSame', linked = 'TestWorkInTakesAFolderBehindALinkedParent'
const killed = 'TestWorkInHoldsWhatAKilledProcessLeaves', beside = 'TestWorkInRunsBesideItsGit', store = 'TestWorkInKeepsTheStoreOpen'
const breaks = [
  ["TreeOf's folder made below os.TempDir()", noTemp, 'treeof.go', 'g.tempDir("gitrun-tree-")', 'os.MkdirTemp("", "gitrun-tree-")'],
  ["TreeOf's folder made below os.TempDir()", killed, 'treeof.go', 'g.tempDir("gitrun-tree-")', 'os.MkdirTemp("", "gitrun-tree-")'],
  ["Excluded's folder made below os.TempDir()", noTemp, 'excluded.go', 's.g.tempDir("gitrun-match-")', 'os.MkdirTemp("", "gitrun-match-")'],
  ["HookKeys' folder made below os.TempDir()", noTemp, 'hookkeys.go', 'g.tempDir("gitrun-config-")', 'os.MkdirTemp("", "gitrun-config-")'],
  ["RemoteRefsOf's folder made below os.TempDir()", noTemp, 'remoterefsof.go', 'g.tempDir("gitrun-url-")', 'os.MkdirTemp("", "gitrun-url-")'],
  ['the hooks folder made below os.TempDir()', noTemp, 'merging.go', 'g.tempDir("gitrun-hooks-")', 'os.MkdirTemp("", "gitrun-hooks-")'],
  ["TreeOf's folder left", noTemp, 'treeof.go', 'errors.Join(err, os.RemoveAll(tmp))', 'errors.Join(err)'],
  ["Excluded's folder left", noTemp, 'excluded.go', 'errors.Join(err, os.RemoveAll(tmp))', 'errors.Join(err)'],
  ["HookKeys' folder left", noTemp, 'hookkeys.go', 'os.Remove(dir)', 'error(nil)'],
  ["RemoteRefsOf's folder left", noTemp, 'remoterefsof.go', 'os.RemoveAll(root)', 'error(nil)'],
  ['the hooks folder left', noTemp, 'merging.go', 'os.Remove(dir)', 'error(nil)'],
  ['a link to a folder taken', refuses, 'workin.go', 'os.Lstat(folder)', 'os.Stat(folder)'],
  ['a file taken', refuses, 'workin.go', 'if !fi.IsDir() {', 'if !fi.IsDir() && folder == "" {'],
  ['a path not absolute or not clean taken', refuses, 'workin.go', 'checkPath(folder); err != nil {', 'checkPath(folder); err != nil && folder == "\\x00" {'],
  ['a path that parts a list taken', refuses, 'workin.go', 'if strings.ContainsRune(folder, filepath.ListSeparator) {', 'if strings.ContainsRune(folder, filepath.ListSeparator) && folder == "" {'],
  ['HookKeys looks for a repository above its folder', inRepo, 'hookkeys.go', ', noRepo: true', ''],
  ['HookKeys looks for a repository above its folder', linked, 'hookkeys.go', ', noRepo: true', ''],
  ["Excluded's git init looks for a repository above its folder", inRepo, 'excluded.go', 'Writes: true, NoAccount: true, noRepo: true}\n}\n\nfunc verbMatchIndex', 'Writes: true, NoAccount: true}\n}\n\nfunc verbMatchIndex'],
  ["the hook read looks for a repository above the run's folder", inRepo, 'include.go', 'read.NoHome, read.noRepo = r.v.Bare, r.v.NoAccount, r.v.NoHome, r.v.noRepo', 'read.NoHome = r.v.Bare, r.v.NoAccount, r.v.NoHome'],
  ["the filter read looks for a repository above the run's folder", inRepo, 'indexwrite.go', 'read.NoHome, read.noRepo = v.Bare, v.NoAccount, v.NoHome, v.noRepo', 'read.NoHome = v.Bare, v.NoAccount, v.NoHome'],
  ["the version read by each of the two", beside, 'workin.go', 'w.work = folder', 'w.work, w.known = folder, &known{}'],
  ['the listings read by each of the two', beside, 'workin.go', 'w.work = folder', 'w.work, w.trees = folder, newCache[[]Entry](maxTrees)'],
  ['the store closed with the Git KeepIn was given to', store, 'git.go', 'runtime.AddCleanup(g.known, ', 'runtime.AddCleanup(g, '],
]
const [shard, shards] = process.argv.slice(2).map(Number)
let bad = 0, ran = 0
for (const [i, [name, test, file, from, to]] of breaks.entries()) {
  if (i % shards !== shard) continue
  ran++
  const path = `gitrun/${file}`, whole = readFileSync(path, 'utf8')
  const cut = whole.split(from).length - 1
  console.log(`::group::${name} (${test})`)
  if (cut !== 1) { console.log(`NOT MADE: ${cut} places`); bad++; console.log('::endgroup::'); continue }
  if (process.env.DRY) { console.log('::endgroup::'); continue }
  writeFileSync(path, whole.replace(from, () => to))
  const r = spawnSync('go', ['test', '-count=1', '-timeout=3m', '-run', `^${test}$`, './gitrun'], { encoding: 'utf8' })
  writeFileSync(path, whole)
  const out = r.stdout + r.stderr
  console.log(out)
  const red = r.status !== 0 && out.includes(`--- FAIL: ${test}`)
  console.log(red ? 'RED, as it must be' : 'NOT RED')
  if (!red) bad++
  console.log('::endgroup::')
}
console.log(`${ran} breaks, ${bad} not red`)
process.exit(bad ? 1 : 0)
