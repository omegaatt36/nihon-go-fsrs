// Compares answers the server really gave with the types in
// frontend/src/lib/models.ts, which are written by hand. The Go tests save every
// answer they decode when API_RESPONSES_DIR is set:
//
//   API_RESPONSES_DIR=<empty dir> go test -count=1 ./internal/app/webapp
//   node scripts/check-api-types.mjs <the same dir>
import { createRequire } from 'node:module';
import { readdirSync, readFileSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = resolve(fileURLToPath(import.meta.url), '../..');
// The frontend already installs TypeScript for svelte-check.
const ts = createRequire(join(root, 'frontend/package.json'))('typescript');
const F = ts.TypeFlags;

/** Below this many different views, the tests have stopped saving their answers. */
const MIN_VIEWS = 40;

/** Reads the Envelope type of file and returns a function that lists how an answer breaks it. */
export function loadEnvelope(file) {
  const program = ts.createProgram([file], {
    strict: true, noEmit: true, skipLibCheck: true, allowImportingTsExtensions: true,
    target: ts.ScriptTarget.ESNext, module: ts.ModuleKind.ESNext, moduleResolution: ts.ModuleResolutionKind.Bundler,
  });
  const checker = program.getTypeChecker();
  const source = program.getSourceFile(file);
  const symbol = checker.getExportsOfModule(checker.getSymbolAtLocation(source)).find((s) => s.name === 'Envelope');
  const property = (type, name) => checker.getTypeOfSymbolAtLocation(type.getProperty(name), source);
  const views = new Map(checker.getDeclaredTypeOfSymbol(symbol).types.flatMap((member) => {
    const view = property(member, 'view');
    return (view.isUnion() ? view.types : [view]).map((literal) => [literal.value, property(member, 'data')]);
  }));

  // Fields the types leave out are fine: the frontend does not read them.
  const mismatches = (value, type, path) => {
    const wrong = (found) => [`${path} is ${found}, not ${checker.typeToString(type)}`];
    if (type.flags & (F.Any | F.Unknown)) return [];
    if (type.isUnion()) {
      const tries = type.types.map((member) => mismatches(value, member, path));
      if (tries.some((found) => found.length === 0)) return [];
      // For an object, name the field that is off in the member it fits best.
      const objects = tries.filter((_, i) => type.types[i].flags & F.Object);
      if (value !== null && typeof value === 'object' && objects.length) return objects.sort((a, b) => a.length - b.length)[0];
      return wrong(value === null ? 'null' : JSON.stringify(value).slice(0, 60));
    }
    // `string & {}` keeps known names in a union that takes any string.
    if (type.isIntersection() && type.types.some((member) => member.flags & F.String)) return typeof value === 'string' ? [] : wrong(typeof value);
    if (value === null) return type.flags & F.Null ? [] : wrong('null');
    if (type.isStringLiteral() || type.isNumberLiteral()) return value === type.value ? [] : wrong(JSON.stringify(value));
    if (type.flags & F.BooleanLiteral) return String(value) === checker.typeToString(type) ? [] : wrong(String(value));
    for (const [flag, name] of [[F.String, 'string'], [F.Number, 'number'], [F.Boolean, 'boolean']]) {
      if (type.flags & flag) return typeof value === name ? [] : wrong(typeof value);
    }
    if (!(type.flags & F.Object)) return wrong(typeof value);

    const item = checker.getIndexTypeOfType(type, ts.IndexKind.Number);
    const entry = checker.getIndexTypeOfType(type, ts.IndexKind.String);
    if (Array.isArray(value)) return item && !entry ? value.flatMap((v) => mismatches(v, item, `${path}[]`)) : wrong('a list');
    if (typeof value !== 'object' || (item && !entry)) return wrong(typeof value);
    const fields = checker.getPropertiesOfType(type);
    const known = new Set(fields.map((field) => field.name));
    return [
      ...fields.flatMap((field) => {
        if (field.name in value) return mismatches(value[field.name], checker.getTypeOfSymbolAtLocation(field, source), `${path}.${field.name}`);
        return field.flags & ts.SymbolFlags.Optional ? [] : [`${path}.${field.name} is missing`];
      }),
      ...(entry ? Object.keys(value).filter((key) => !known.has(key)).flatMap((key) => mismatches(value[key], entry, `${path}{}`)) : []),
    ];
  };
  return ({ view, data }) => (views.has(view) ? mismatches(data ?? null, views.get(view), view) : [`${view} is not a view of Envelope`]);
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const dir = process.argv[2];
  if (!dir) throw new Error('usage: node scripts/check-api-types.mjs <dir of saved answers>');
  const check = loadEnvelope(join(root, 'frontend/src/lib/models.ts'));
  const views = new Set();
  const problems = new Set();
  for (const file of readdirSync(dir)) {
    const answer = JSON.parse(readFileSync(join(dir, file), 'utf8'));
    views.add(answer.view);
    for (const problem of check(answer)) problems.add(problem);
  }
  for (const problem of [...problems].sort()) console.error(problem);
  if (views.size < MIN_VIEWS) console.error(`only ${views.size} views were saved; run the Go tests with -count=1 and API_RESPONSES_DIR set`);
  if (problems.size || views.size < MIN_VIEWS) process.exit(1);
  console.log(`the answers of ${views.size} views match frontend/src/lib/models.ts`);
}
