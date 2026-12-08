import type { QueryAstNode } from "@/@types/alertRule";

export const SPECIAL_KEYS = ["data-source", "data-source-alert-name", "alertname"] as const;

type LexToken =
  | { type: "LPAREN"; pos: number; end: number }
  | { type: "RPAREN"; pos: number; end: number }
  | { type: "AND"; pos: number; end: number }
  | { type: "OR"; pos: number; end: number }
  | { type: "NOT"; pos: number; end: number }
  | { type: "TERM"; key: string; value: string; pos: number; end: number };

type ParsedExpr =
  | { kind: "TERM"; key: string; value: string }
  | { kind: "NOT"; right: ParsedExpr }
  | { kind: "AND"; left: ParsedExpr; right: ParsedExpr }
  | { kind: "OR"; left: ParsedExpr; right: ParsedExpr };

export type ValidationResult =
  | { valid: true }
  | { valid: false; error: string; from?: number; to?: number };

class QueryParseError extends Error {
  from?: number;
  to?: number;

  constructor(message: string, from?: number, to?: number) {
    super(message);
    this.name = "QueryParseError";
    this.from = from;
    this.to = to;
  }
}

function tokenize(input: string): LexToken[] {
  const tokens: LexToken[] = [];
  let i = 0;

  while (i < input.length) {
    const ch = input[i];

    if (/\s/.test(ch)) {
      i += 1;
      continue;
    }

    if (ch === "(") {
      tokens.push({ type: "LPAREN", pos: i, end: i + 1 });
      i += 1;
      continue;
    }

    if (ch === ")") {
      tokens.push({ type: "RPAREN", pos: i, end: i + 1 });
      i += 1;
      continue;
    }

    if (ch === "&") {
      if (input[i + 1] !== "&") {
        throw new QueryParseError(
          `Expected "&&" instead of single "&" at position ${i + 1}.`,
          i,
          i + 1
        );
      }
      tokens.push({ type: "AND", pos: i, end: i + 2 });
      i += 2;
      continue;
    }

    if (ch === "|") {
      if (input[i + 1] !== "|") {
        throw new QueryParseError(
          `Expected "||" instead of single "|" at position ${i + 1}.`,
          i,
          i + 1
        );
      }
      tokens.push({ type: "OR", pos: i, end: i + 2 });
      i += 2;
      continue;
    }

    if (ch === "!") {
      tokens.push({ type: "NOT", pos: i, end: i + 1 });
      i += 1;
      continue;
    }

    if (ch === ":") {
      throw new QueryParseError(`Expected a key name before ":" at position ${i + 1}.`, i, i + 1);
    }

    if (/[a-zA-Z0-9_.-]/.test(ch)) {
      const start = i;
      let key = "";
      while (i < input.length && /[a-zA-Z0-9_.-]/.test(input[i])) {
        key += input[i];
        i += 1;
      }

      if (i >= input.length || input[i] !== ":") {
        throw new QueryParseError(
          `Expected ":" after key "${key}" at position ${start + 1}.`,
          start,
          i
        );
      }

      i += 1; // skip ':'

      while (i < input.length && /[ \t]/.test(input[i])) {
        i += 1;
      }

      if (i >= input.length) {
        throw new QueryParseError(`Expected a value after "${key}:".`, start, i);
      }

      let value = "";
      if (input[i] === '"') {
        i += 1; // skip opening quote
        while (i < input.length && input[i] !== '"') {
          if (input[i] === "\\" && i + 1 < input.length) {
            i += 1;
          }
          value += input[i];
          i += 1;
        }
        if (i >= input.length || input[i] !== '"') {
          throw new QueryParseError(`Unclosed quote in "${key}:" value.`, start, i);
        }
        i += 1; // skip closing quote
      } else {
        while (i < input.length && !/[\s()&|!{}":]/.test(input[i])) {
          value += input[i];
          i += 1;
        }
        if (i < input.length && (input[i] === ":" || input[i] === '"')) {
          throw new QueryParseError(
            `Unexpected "${input[i]}" in "${key}:" value at position ${i + 1}.`,
            i,
            i + 1
          );
        }
      }

      if (!value.trim()) {
        throw new QueryParseError(`Key "${key}:" requires a non-empty value.`, start, i);
      }

      tokens.push({ type: "TERM", key, value: value.trim(), pos: start, end: i });
      continue;
    }

    throw new QueryParseError(`Unexpected character "${ch}" at position ${i + 1}.`, i, i + 1);
  }

  return tokens;
}

function parseTokens(tokens: LexToken[]): ParsedExpr {
  let pos = 0;

  function peek(): LexToken | undefined {
    return tokens[pos];
  }

  function consume(): LexToken {
    const tok = tokens[pos];
    pos += 1;
    return tok;
  }

  function formatTokenLabel(tok: LexToken): string {
    switch (tok.type) {
      case "AND":
        return '"&&"';
      case "OR":
        return '"||"';
      case "NOT":
        return '"!"';
      case "LPAREN":
        return '"("';
      case "RPAREN":
        return '")"';
      case "TERM":
        return `"${tok.key}:${tok.value}"`;
    }
  }

  function parseOr(): ParsedExpr {
    let left = parseAnd();
    while (peek()?.type === "OR") {
      const op = consume();
      const next = peek();
      if (!next) {
        throw new QueryParseError('Query cannot end with "||".', op.pos, op.end);
      }
      if (next.type === "AND" || next.type === "OR" || next.type === "RPAREN") {
        throw new QueryParseError(
          `Expected a term or "(" after "||", found ${formatTokenLabel(next)}.`,
          next.pos,
          next.end
        );
      }
      const right = parseAnd();
      left = { kind: "OR", left, right };
    }
    return left;
  }

  function parseAnd(): ParsedExpr {
    let left = parseUnary();
    while (peek()?.type === "AND") {
      const op = consume();
      const next = peek();
      if (!next) {
        throw new QueryParseError('Query cannot end with "&&".', op.pos, op.end);
      }
      if (next.type === "AND" || next.type === "OR" || next.type === "RPAREN") {
        throw new QueryParseError(
          `Expected a term or "(" after "&&", found ${formatTokenLabel(next)}.`,
          next.pos,
          next.end
        );
      }
      const right = parseUnary();
      left = { kind: "AND", left, right };
    }
    return left;
  }

  function parseUnary(): ParsedExpr {
    if (peek()?.type === "NOT") {
      const op = consume();
      const next = peek();
      if (!next || next.type === "AND" || next.type === "OR" || next.type === "RPAREN") {
        throw new QueryParseError(
          'Expected a term or "(" after "!".',
          next ? next.pos : op.pos,
          next ? next.end : op.end
        );
      }
      return { kind: "NOT", right: parseUnary() };
    }
    return parsePrimary();
  }

  function parsePrimary(): ParsedExpr {
    const tok = peek();
    if (!tok) {
      throw new QueryParseError("Unexpected end of query.");
    }

    if (tok.type === "LPAREN") {
      const openTok = consume();
      const next = peek();
      if (next?.type === "RPAREN") {
        throw new QueryParseError('Empty parentheses "()" are not allowed.', openTok.pos, next.end);
      }
      if (!next) {
        throw new QueryParseError('Unclosed "(" in query.', openTok.pos, openTok.end);
      }
      const expr = parseOr();
      const closing = peek();
      if (!closing || closing.type !== "RPAREN") {
        throw new QueryParseError('Unclosed "(" in query.', openTok.pos, openTok.end);
      }
      consume();
      return expr;
    }

    if (tok.type === "TERM") {
      consume();
      return { kind: "TERM", key: tok.key, value: tok.value };
    }

    if (tok.type === "AND" || tok.type === "OR") {
      throw new QueryParseError(
        `Unexpected ${formatTokenLabel(tok)} at position ${tok.pos + 1}.`,
        tok.pos,
        tok.end
      );
    }

    if (tok.type === "RPAREN") {
      throw new QueryParseError('Unexpected ")" without matching "(".', tok.pos, tok.end);
    }

    throw new QueryParseError(`Unexpected token ${formatTokenLabel(tok)}.`, tok.pos, tok.end);
  }

  const expr = parseOr();
  const leftover = peek();
  if (leftover) {
    if (leftover.type === "RPAREN") {
      throw new QueryParseError('Unexpected ")" without matching "(".', leftover.pos, leftover.end);
    }
    throw new QueryParseError(
      `Expected operator "&&" or "||" before ${formatTokenLabel(leftover)}.`,
      leftover.pos,
      leftover.end
    );
  }

  return expr;
}

export function validateTextQuery(input: string): ValidationResult {
  if (!input || !input.trim()) {
    return { valid: false, error: "Query cannot be empty." };
  }

  try {
    const tokens = tokenize(input);
    if (tokens.length === 0) {
      return { valid: false, error: "Query cannot be empty." };
    }
    parseTokens(tokens);
    return { valid: true };
  } catch (err) {
    if (err instanceof QueryParseError) {
      return {
        valid: false,
        error: err.message,
        from: err.from ?? Math.max(0, input.trimEnd().length - 1),
        to: err.to ?? input.trimEnd().length
      };
    }
    return { valid: false, error: "Invalid query syntax." };
  }
}

export function compileTextQueryToAst(
  input: string,
  dataSources?: Array<{ id: string; name: string }>
): QueryAstNode {
  const tokens = tokenize(input);
  const expr = parseTokens(tokens);
  const nameToId = new Map((dataSources ?? []).map((ds) => [ds.name, ds.id]));

  function toAst(node: ParsedExpr): QueryAstNode {
    switch (node.kind) {
      case "OR":
        return {
          token: { type: "OR" },
          left: toAst(node.left),
          right: toAst(node.right)
        };
      case "AND":
        return {
          token: { type: "AND" },
          left: toAst(node.left),
          right: toAst(node.right)
        };
      case "NOT":
        return {
          token: { type: "NOT" },
          right: toAst(node.right)
        };
      case "TERM": {
        if (node.key === "data-source") {
          const id = nameToId.get(node.value) ?? node.value;
          return {
            token: { type: "LITERAL", literal: `dataSourceId:${id}` }
          };
        }
        if (node.key === "data-source-alert-name" || node.key === "alertname") {
          return {
            token: { type: "LITERAL", literal: `alertname:${node.value}` }
          };
        }
        return {
          token: { type: "LITERAL", literal: `${node.key}:${node.value}` }
        };
      }
    }
  }

  return toAst(expr);
}
