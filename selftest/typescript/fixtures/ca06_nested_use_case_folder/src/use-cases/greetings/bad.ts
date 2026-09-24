/**
 * Proves ring classification (and every check that scans "use-cases/") reads only the FIRST path
 * segment under srcRoot — a violation two levels deep under a feature folder must still be seen.
 */
function debugDump(x: string): void {
  console.log(x);
}
