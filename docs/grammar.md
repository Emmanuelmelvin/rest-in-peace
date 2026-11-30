# RIP BASIC grammar

This is the formal grammar of RIP BASIC, written down from the hand-written parser in [`internal/compiler/parser`](../internal/compiler/parser) (Requirement 17.5). For what each construct *means*, see the [language reference](language.md).

The grammar only says what parses. Some programs parse and are still rejected by the checker, for example `GOTO` in structured mode. Those rules are listed in [Rules checked after parsing](#rules-checked-after-parsing).

`TestGrammarDoc` in `internal/compiler/parser/grammar_doc_test.go` keeps this file honest. It fails when a keyword the lexer knows is missing from the grammar, or when a rule is used but never defined (or defined but never used). If you add syntax, add it here in the same change.

## Notation

ISO-style EBNF:

| Notation | Meaning |
|---|---|
| `rule = … ;` | definition |
| `"WORD"`, `'"'` | terminal; keywords are matched case-insensitively |
| `a b` | sequence |
| `a \| b` | choice |
| `[ a ]` | optional |
| `{ a }` | zero or more |
| `( a )` | grouping |
| `(* … *)` | comment |

## Lexical grammar

The lexer works line by line. Spaces, tabs and `\r` between tokens are ignored, and comments produce no tokens.

```ebnf
letter      = "A" … "Z" | "a" … "z" | "_" ;
digit       = "0" … "9" ;

name        = letter { letter | digit } ;          (* any spelling that is not a keyword *)
number      = digit { digit } [ "." digit { digit } ]
              [ ( "e" | "E" ) [ "+" | "-" ] digit { digit } ] ;
string      = '"' { string_char } '"' ;            (* must close on the same line *)
string_char = '\"' | '\\' | ? any character except '"', \r\n and \n ? ;
comment     = ( "'" | "REM" ) { ? any character except \n ? } ;
line_number = digit { digit } ;                    (* first token of a classic-mode line *)
newline     = "\n" ;                               (* "\r\n" works too *)
```

- **Keywords** are reserved, and case-insensitive: `print`, `Print` and `PRINT` are the same token. A keyword can still be a member name after `.`, as in `req.params.end`.
- **`REM`** starts a comment only as a whole word, so `REMAINDER` is a name. After a `.` it is a member name.
- **Names** are case-insensitive. Member names after `.` and map keys keep their case.
- **Line continuation:** a physical line that ends with `(`, `[`, `{` or `,` continues on the next line, so long calls, maps and arrays can span lines. A continuation line never has a line number.
- **Mode** is fixed per file. The file is classic if its first line that is not blank and not a comment starts with a digit, and structured otherwise. A line that doesn't fit the file's mode is a `?SYNTAX ERROR`.
- **Byte order mark:** a UTF-8 BOM at the start of the file is skipped.

## Files

```ebnf
file            = structured_file | classic_file ;

structured_file = block ;
classic_file    = { classic_line } ;
classic_line    = line_number [ statement { ":" statement } ] newline ;

(* A block is the body of a FUNCTION, IF, FOR and so on. In classic mode its
   lines may carry line numbers and use ":" between statements, so a block can
   span several numbered lines. *)
block           = { [ line_number ] [ statement { ":" statement } ] newline } ;
```

In classic mode, lines run in line-number order, whatever order they're written in, and a later line with the same number replaces the earlier one. `":"` separates statements only in classic mode; in structured mode it appears only inside map literals.

## Statements

```ebnf
statement       = assignment | call_statement | print_statement
                | dim_statement | shared_dim | const_decl | export_decl
                | function_decl | sub_decl | import_decl | test_decl
                | if_statement | for_statement | for_each_statement
                | while_statement | do_statement | select_statement
                | exit_statement | end_statement | return_statement
                | try_statement | throw_statement
                | route_statement | route_group | use_statement
                | respond_statement | serve_statement
                | dbconnect_statement | transaction_statement
                | log_statement | expect_statement
                | spawn_statement | every_statement | parallel_statement
                | goto_statement | gosub_statement | on_goto_statement ;
```

### Assignment, calls and PRINT

```ebnf
assignment      = [ "LET" ] target "=" expr ;
target          = name { "." member | "[" expr "]" } ;
call_statement  = postfix_expr ;                   (* must end in a call: Save(order), db.Close() *)
print_statement = "PRINT" [ expr { ( "," | ";" ) expr } [ "," | ";" ] ] ;
```

### Declarations

```ebnf
dim_statement   = "DIM" name "AS" type [ "=" expr ] ;
shared_dim      = "SHARED" dim_statement ;
const_decl      = "CONST" name "=" expr ;
export_decl     = "EXPORT" ( function_decl | sub_decl | const_decl ) ;

function_decl   = "FUNCTION" name "(" [ params ] ")" [ "AS" type ] newline
                  block "END" "FUNCTION" ;
sub_decl        = "SUB" name "(" [ params ] ")" newline
                  block "END" "SUB" ;
params          = param { "," param } ;
param           = name [ "AS" type ] [ "=" expr ] ;

(* NUMBER, INTEGER, STRING, BOOLEAN, MAP, ARRAY, DECIMAL, DATE, NIL or ANY.
   The checker rejects any other name. *)
type            = name | "NIL" ;

import_decl     = "IMPORT" ( string
                           | "{" [ name { "," name } [ "," ] ] "}" "FROM" [ "GO" ] string
                           | name "FROM" "GO" string ) ;

test_decl       = "TEST" string newline block "END" "TEST" ;
```

### Control flow

```ebnf
if_statement       = "IF" expr "THEN" inline_statements
                   | "IF" expr "THEN" newline block
                     { "ELSEIF" expr "THEN" newline block }
                     [ "ELSE" newline block ]
                     "END" "IF" ;
(* The single-line form: everything after THEN on the same line. There is no
   ELSE on a single-line IF, and ":" joins statements only in classic mode. *)
inline_statements  = statement { ":" statement } ;

for_statement      = "FOR" name "=" expr "TO" expr [ "STEP" expr ] newline
                     block "NEXT" [ name ] ;
for_each_statement = "FOR" "EACH" name "IN" expr newline
                     block "NEXT" [ name ] ;
while_statement    = "WHILE" expr newline block "WEND" ;
do_statement       = "DO" newline block "LOOP" [ "UNTIL" expr ] ;

select_statement   = "SELECT" "CASE" expr newline
                     { "CASE" expr { "," expr } newline block }
                     [ "CASE" "ELSE" newline block ]
                     "END" "SELECT" ;

exit_statement     = "EXIT" ( "FOR" | "WHILE" | "DO" ) ;
end_statement      = "END" ;
return_statement   = "RETURN" [ expr ] ;
```

### Errors

```ebnf
try_statement   = "TRY" newline block
                  "CATCH" name newline block
                  [ "FINALLY" newline block ]
                  "END" "TRY" ;
throw_statement = "THROW" expr ;
```

### HTTP

```ebnf
route_statement   = "ROUTE" http_method string ( "CALL" name | "GOSUB" line_ref ) ;
route_group       = "ROUTE" "GROUP" string newline
                    { [ route_statement ] newline }
                    "END" "GROUP" ;
http_method       = name ;                         (* GET, POST, PUT, PATCH, DELETE, HEAD or OPTIONS *)

use_statement     = "USE" expr [ "ON" string ] ;
respond_statement = "RESPOND" expr "," expr [ "," expr ] ;   (* status, value [, headers] *)
serve_statement   = "SERVE" [ expr ] ;                       (* optional port *)
```

### Data, logging and tests

```ebnf
dbconnect_statement   = "DBCONNECT" expr [ "AS" name ] ;
transaction_statement = "TRANSACTION" [ "ON" name ] newline
                        block "END" "TRANSACTION" ;
log_statement         = "LOG" expr "," expr [ "," expr ] ;   (* level, message [, fields] *)
expect_statement      = "EXPECT" expr [ "," expr ] ;         (* condition [, message] *)
```

### Concurrency

```ebnf
spawn_statement    = "SPAWN" postfix_expr ;          (* must be a call: SPAWN SendEmail(addr) *)
every_statement    = "EVERY" expr "CALL" name ;      (* interval in ms, then the handler *)
parallel_statement = "PARALLEL" newline block "END" "PARALLEL" ;
```

### Classic jumps

```ebnf
goto_statement    = "GOTO" line_ref ;
gosub_statement   = "GOSUB" line_ref ;
on_goto_statement = "ON" expr "GOTO" line_ref { "," line_ref } ;
line_ref          = number ;                         (* a whole number *)
```

## Expressions

```ebnf
expr         = unary { binary_op unary } ;           (* grouped by the precedence table below *)
binary_op    = "OR" | "AND"
             | "=" | "<>" | "<" | ">" | "<=" | ">="
             | "&"
             | "+" | "-"
             | "*" | "/" | '\' | "MOD"
             | "^" ;
unary        = "-" unary | "NOT" unary | postfix_expr ;

postfix_expr = primary { "." member | "[" expr "]" | "(" [ list ] ")" } ;
member       = name | keyword ;                      (* req.params.end is fine *)
keyword      = ? any reserved word ? ;

primary      = name | number | string
             | "TRUE" | "FALSE" | "NIL"
             | "(" expr ")"
             | array_literal | map_literal ;
array_literal = "[" [ list ] "]" ;
map_literal  = "{" [ pair { "," pair } [ "," ] ] "}" ;
pair         = string ":" expr ;                     (* keys are always strings *)
list         = expr { "," expr } [ "," ] ;
```

Inside `( )`, `[ ]` and `{ }`, newlines are allowed after the opening bracket, after each comma and before the closing bracket. A trailing comma is allowed.

### Precedence

From loosest to tightest. All binary operators are left-associative except `^`.

| Level | Operators | Notes |
|---|---|---|
| 1 | `OR` | short-circuits |
| 2 | `AND` | short-circuits |
| 3 | `NOT` | prefix; applies to everything up to the next `AND` or `OR`, so `NOT a = b` is `NOT (a = b)` |
| 4 | `=` `<>` `<` `>` `<=` `>=` | `=` is comparison inside an expression and assignment only at the start of a statement |
| 5 | `&` | string concatenation |
| 6 | `+` `-` | |
| 7 | `*` `/` `\` `MOD` | `\` is integer division |
| 8 | `^` | right-associative: `2 ^ 3 ^ 2` is `2 ^ 9` |
| 9 | unary `-` | binds tighter than `^`, so `-2 ^ 2` is `4` |
| 10 | `.name` `[i]` `(args)` | postfix |

## Rules checked after parsing

These programs parse, and then a later stage (the parser's own checks, the checker or the code generator) rejects them:

| Rule | Error |
|---|---|
| `GOTO`, `GOSUB` and `ON … GOTO` only in classic mode | `?SYNTAX ERROR` |
| `TRY`, `TRANSACTION` only in structured mode | `?SYNTAX ERROR` |
| `FUNCTION`, `SUB`, `IMPORT`, `EXPORT`, `SHARED` and `TEST` only at the top level of a file | `?SYNTAX ERROR` (reported by the parser) |
| `SERVE` and `ROUTE GROUP` only in top-level code | `?SYNTAX ERROR` |
| `TEST` only in files named `*.test.bas` | `?SYNTAX ERROR` |
| A `TRY` needs a `CATCH`; at most one `CATCH`, before any `FINALLY` | `?SYNTAX ERROR` (reported by the parser) |
| `CASE ELSE` must be the last `CASE`; `ELSE` must be the last branch of an `IF` | `?SYNTAX ERROR` (reported by the parser) |
| `NEXT name` must name the `FOR` variable | `?SYNTAX ERROR` (reported by the parser) |
| Names must be defined; a `FUNCTION` or `SUB` may be called before its declaration | `?UNDEFINED ERROR` |
| `AS` types must be one of the types listed under `type` | `?UNDEFINED ERROR` |
| `RESPOND` needs a status from 100 to 599 | `?TYPE MISMATCH ERROR` |
| A value or operator the compiler can prove has the wrong type, such as `DIM n AS INTEGER = "five"` or `"A" - 1` | `?TYPE MISMATCH ERROR` |

See [section 14 of the language reference](language.md#14-diagnostics-and-warnings) for every diagnostic.
