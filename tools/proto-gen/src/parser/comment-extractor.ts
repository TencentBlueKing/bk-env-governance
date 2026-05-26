/**
 * Proto 文件注释提取器
 * 从原始 proto 文件文本中提取 // 注释，并关联到对应的声明
 */

/**
 * Proto 注释映射表
 */
export interface ProtoCommentMap {
  /** message 名 → 注释 */
  messages: Map<string, string>;
  /** "messageName.fieldName" → 注释 */
  fields: Map<string, string>;
  /** service 名 → 注释 */
  services: Map<string, string>;
  /** "serviceName.rpcName" → 注释 */
  rpcs: Map<string, string>;
  /** enum 名 → 注释 */
  enums: Map<string, string>;
  /** "enumName.valueName" → 注释 */
  enumValues: Map<string, string>;
}

interface ScopeInfo {
  type: 'message' | 'service' | 'enum';
  name: string;
}

/**
 * 从原始 proto 文件内容中提取所有 // 注释
 *
 * 支持的注释格式：
 * - 行前注释：声明前紧挨的连续 // 行（空行中断）
 * - 行尾注释：声明同一行的 // 注释
 * - 多行注释：连续多行的 //，合并为一个注释
 * - 合并：字段同时有行前和行尾注释时，两者合并
 */
export function extractProtoComments(rawContent: string): ProtoCommentMap {
  const result: ProtoCommentMap = {
    messages: new Map(),
    fields: new Map(),
    services: new Map(),
    rpcs: new Map(),
    enums: new Map(),
    enumValues: new Map(),
  };

  const lines = rawContent.split('\n');
  let pendingComments: string[] = [];
  let currentScope: ScopeInfo | null = null;
  let braceDepth = 0;

  for (const line of lines) {
    const trimmed = line.trim();

    if (trimmed === '') {
      pendingComments = [];
      continue;
    }

    const commentOnlyMatch = trimmed.match(/^\/\/\s?(.*)/);
    if (commentOnlyMatch) {
      pendingComments.push(commentOnlyMatch[1]!);
      continue;
    }

    const leadingComment = pendingComments.join('\n');
    pendingComments = [];

    const codeWithoutStrings = trimmed.replace(/"[^"]*"/g, '');
    const trailingIdx = codeWithoutStrings.indexOf('//');
    let trailingComment = '';
    if (trailingIdx >= 0) {
      const afterSlashes = trimmed.slice(
        trimmed.indexOf('//', trailingIdx) + 2,
      );
      trailingComment = afterSlashes.replace(/^\s*/, '').replace(/\s*$/, '');
    }

    const openBraces = (codeWithoutStrings.match(/\{/g) || []).length;
    const closeBraces = (codeWithoutStrings.match(/\}/g) || []).length;

    if (braceDepth === 0) {
      const messageMatch = trimmed.match(/^message\s+(\w+)/);
      if (messageMatch) {
        const name = messageMatch[1]!;
        if (leadingComment) result.messages.set(name, leadingComment);
        currentScope = { type: 'message', name };
      }

      const serviceMatch = trimmed.match(/^service\s+(\w+)/);
      if (serviceMatch) {
        const name = serviceMatch[1]!;
        if (leadingComment) result.services.set(name, leadingComment);
        currentScope = { type: 'service', name };
      }

      const enumMatch = trimmed.match(/^enum\s+(\w+)/);
      if (enumMatch) {
        const name = enumMatch[1]!;
        if (leadingComment) result.enums.set(name, leadingComment);
        currentScope = { type: 'enum', name };
      }
    } else if (braceDepth === 1 && currentScope) {
      if (currentScope.type === 'message') {
        const nestedMsgMatch = trimmed.match(/^message\s+(\w+)/);
        if (nestedMsgMatch) {
          const name = nestedMsgMatch[1]!;
          const comment = leadingComment || trailingComment;
          if (comment) result.messages.set(name, comment);
        }

        const nestedEnumMatch = trimmed.match(/^enum\s+(\w+)/);
        if (nestedEnumMatch) {
          const name = nestedEnumMatch[1]!;
          const comment = leadingComment || trailingComment;
          if (comment) result.enums.set(name, comment);
        }

        const fieldMatch = trimmed.match(
          /^(?:repeated\s+|optional\s+)?(?:map<[^>]+>|\S+)\s+(\w+)\s*=\s*\d+/,
        );
        if (fieldMatch) {
          const fieldName = fieldMatch[1]!;
          const parts: string[] = [];
          if (leadingComment) parts.push(leadingComment);
          if (trailingComment) parts.push(trailingComment);
          const comment = parts.join(' ');
          if (comment) {
            result.fields.set(`${currentScope.name}.${fieldName}`, comment);
          }
        }
      }

      if (currentScope.type === 'service') {
        const rpcMatch = trimmed.match(/^rpc\s+(\w+)/);
        if (rpcMatch) {
          const rpcName = rpcMatch[1]!;
          const comment = leadingComment || trailingComment;
          if (comment) {
            result.rpcs.set(`${currentScope.name}.${rpcName}`, comment);
          }
        }
      }

      if (currentScope.type === 'enum') {
        const valueMatch = trimmed.match(/^(\w+)\s*=\s*-?\d+/);
        if (valueMatch) {
          const valueName = valueMatch[1]!;
          const comment = trailingComment || leadingComment;
          if (comment) {
            result.enumValues.set(`${currentScope.name}.${valueName}`, comment);
          }
        }
      }
    }

    braceDepth += openBraces - closeBraces;

    if (braceDepth === 0 && currentScope) {
      currentScope = null;
    }
  }

  return result;
}

export default { extractProtoComments };
