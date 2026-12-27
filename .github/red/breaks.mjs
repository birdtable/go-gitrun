// Each break of gitrun/excluded.go, made one at a time, with the one test that must fail by it.
import { readFileSync, writeFileSync } from 'node:fs'
import { spawnSync } from 'node:child_process'
const file = 'gitrun/excluded.go'
const whole = readFileSync(file, 'utf8')
const breaks = [
  ['names from root, not from folder', 'TestExcludedAnswersWhatAnIgnoreFileLeavesOut', 'names[i] = f.Path[len(prefix):]', 'names[i] = f.Path'],
  ['submodules kept', 'TestExcludedAnswersWhatAnIgnoreFileLeavesOut', 'return e.Submodule || !strings', 'return !strings'],
  ['ignorecase = true', 'TestExcludedByExactCaseIsExactWhateverIgnoreCaseSays', 'ignorecase = false', 'ignorecase = true'],
  ['a set keeps its capitals', 'TestExcludedFoldsAsciiLettersInEveryPattern', 'prev, line[i] = line[i], lower(line[i])', 'prev = line[i]'],
  ['an escaped [ opens a set', 'TestExcludedFoldsAsciiLettersInEveryPattern', "if line[i] == '\\\\' && i+1 < len(line) {", "if i < 0 {"],
  ['[:upper:] rewritten outside a set', 'TestExcludedFoldsAsciiLettersInEveryPattern', 'out := bytes.Clone(text)', 'out := bytes.ReplaceAll(text, []byte("[:upper:]"), []byte("[:lower:]"))'],
  ['a class name made small', 'TestExcludedFoldsAsciiLettersInEveryPattern', 'bytes.Replace(line[i:i+n], []byte("[:upper:]"), []byte("[:lower:]"), 1)', 'bytes.Replace(bytes.ToLower(line[i:i+n]), []byte("[:upper:]"), []byte("[:lower:]"), 1)'],
  ['a range from a small letter to a capital is written', 'TestExcludedFoldsAsciiLettersInEveryPattern', 'return lower(lo) != lo && lower(hi) != hi', 'return lower(hi) != hi'],
  ['a set that ends nowhere is written', 'TestExcludedFoldsAsciiLettersInEveryPattern', "return 0, bytes.IndexByte(set, ']') < 0", 'return 0, true'],
  ['a comment is read as a pattern', 'TestExcludedFoldsAsciiLettersInEveryPattern', '!bytes.HasPrefix(line, []byte("#")) && ', ''],
  ['a file beside a folder of its spelling let through', 'TestExcludedRefusesWhatItCannotAsk', 'if in[dir] {', 'if in[dir] && i < 0 {'],
  ['the folder unchecked', 'TestExcludedRefusesWhatItCannotAsk', 'checkTreePath(folder); err != nil {', 'checkTreePath(folder); err != nil && folder == "" {'],
  ['every text answered by the first', 'TestExcludedAnswersEachTextByItself', '"text"), written[i])', '"text"), written[0])'],
  ['an index a text', 'TestExcludedMakesItsIndexOnce', 'if out[i].Files, err = m', 'if err := m.index(ctx, info); err != nil {\n\t\t\treturn err\n\t\t}\n\t\tif out[i].Files, err = m'],
  ['git started for no file', 'TestExcludedMakesItsIndexOnce', 'if len(files) == 0 {', 'if len(files) < 0 {'],
  ['a path not taken passed over', 'TestExcludedOfAPathGitDoesNotTakeIsNotTaken', 'if missing.Count > 0 {', 'if missing.Count < 0 {'],
  ["the account's configuration read", 'TestExcludedOfAPathGitDoesNotTakeIsNotTaken', /, NoAccount: true/g, ''],
  ["each path by its file's own object name", 'TestExcludedInARepositoryOfSHA256', '"100644 " + matchObject + ', '"100644 " + f.Object + '],
  ['the temporary folder left', 'TestExcludedLeavesNothingBehind', 'errors.Join(err, os.RemoveAll(tmp))', 'errors.Join(err)'],
  ["the match run in the project's folder", 'TestExcludedLeavesNothingBehind', 'path: s.path, dir: tmp}', 'path: s.path, dir: s.dir}'],
]
let bad = 0
for (const [name, test, from, to] of breaks) {
  const cut = typeof from === 'string' ? whole.split(from).length - 1 : 1
  const made = whole.replace(from, () => to)
  console.log(`::group::${name} (${test})`)
  if (cut !== 1 || made === whole) { console.log(`NOT MADE: ${cut} places`); bad++; console.log('::endgroup::'); continue }
  writeFileSync(file, made)
  const r = spawnSync('go', ['test', '-count=1', '-run', `^${test}$`, './gitrun'], { encoding: 'utf8' })
  const out = r.stdout + r.stderr
  console.log(out)
  const red = r.status !== 0 && out.includes(`--- FAIL: ${test}`)
  console.log(red ? 'RED, as it must be' : 'NOT RED')
  if (!red) bad++
  console.log('::endgroup::')
}
writeFileSync(file, whole)
console.log(`${breaks.length} breaks, ${bad} not red`)
process.exit(bad ? 1 : 0)
