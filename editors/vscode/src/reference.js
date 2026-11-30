'use strict';

// Reference data for completion, hover and signature help. The data lives in
// reference.json, which the rip language server (`rip lsp`) embeds too, so the
// editor and the server always describe the language the same way. It follows
// .kiro/steering/language.md and .kiro/specs/rip-basic/requirements.md; when
// either changes, update reference.json and syntaxes/ripbasic.tmLanguage.json
// together. test/reference.test.js checks it against the compiler.
//
// mode: "classic" means the item is valid only in classic (line-numbered)
// files. Everything else is valid in both modes.

/** @typedef {{ name: string, params: string[], returns: string, doc: string, mode?: string, middleware?: boolean }} Builtin */
/** @typedef {{ name: string, doc: string, syntax?: string, snippet?: string, mode?: string }} Keyword */

/** @type {{ builtins: Builtin[], keywords: Keyword[], types: { name: string, doc: string }[], httpMethods: string[], logLevels: string[] }} */
const data = require('./reference.json');

module.exports = {
  builtins: data.builtins,
  keywords: data.keywords,
  types: data.types,
  httpMethods: data.httpMethods,
  logLevels: data.logLevels,
};
