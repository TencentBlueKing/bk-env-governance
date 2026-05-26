/**
 * Proto 文件读取器模块
 * 负责读取和解析 .proto 文件
 */

import * as fs from 'node:fs';
import * as path from 'node:path';
import protobuf from 'protobufjs';
import { extractProtoComments, type ProtoCommentMap } from './comment-extractor.js';

export interface ProtoFile {
  /** 文件路径 */
  filePath: string;
  /** 文件名（不含扩展名） */
  fileName: string;
  /** 包名 */
  packageName: string;
  /** 解析后的 protobuf Root 对象 */
  root: protobuf.Root;
  /** 从原始文件提取的注释映射 */
  commentMap: ProtoCommentMap;
}

export interface ProtoReaderOptions {
  /** proto 文件所在目录 */
  inputDir: string;
  /** 包含的文件模式（glob 模式） */
  include?: string[];
  /** 排除的文件模式 */
  exclude?: string[];
}

// 全局项目根目录缓存
let globalProjectRoot: string | null = null;

/**
 * 查找项目根目录
 */
function findProjectRoot(startPath: string): string {
  let current = startPath;
  while (current !== path.dirname(current)) {
    const apiProtoPath = path.join(current, 'api', 'proto');
    const thirdPartyPath = path.join(current, 'third_party');
    if (fs.existsSync(apiProtoPath) && fs.existsSync(thirdPartyPath)) {
      return current;
    }
    current = path.dirname(current);
  }
  return startPath;
}

/**
 * 读取单个 proto 文件
 * @param filePath proto 文件路径
 * @returns 解析后的 ProtoFile 对象
 */
export async function readProtoFile(filePath: string): Promise<ProtoFile> {
  const absolutePath = path.resolve(filePath);

  if (!fs.existsSync(absolutePath)) {
    throw new Error(`Proto file not found: ${absolutePath}`);
  }

  // 查找或使用缓存的项目根目录
  if (!globalProjectRoot) {
    globalProjectRoot = findProjectRoot(path.dirname(absolutePath));
  }
  const projectRoot = globalProjectRoot;

  const root = new protobuf.Root();

  // 设置 proto 文件加载路径，以便解析 import 语句
  root.resolvePath = (origin: string, target: string): string => {
    // 处理 google/protobuf 等标准库路径
    if (target.startsWith('google/')) {
      // 优先在项目的 third_party 目录查找
      const googleProtoPath = path.join(projectRoot, 'third_party', target);
      if (fs.existsSync(googleProtoPath)) {
        return googleProtoPath;
      }

      // 回退到 protobufjs 自带的 google proto 文件
      const protobufjsPath = path.join(__dirname, '..', '..', 'node_modules', 'protobufjs', target);
      if (fs.existsSync(protobufjsPath)) {
        return protobufjsPath;
      }
    }
    // 默认相对路径解析
    return path.resolve(path.dirname(origin), target);
  };

  try {
    await root.load(absolutePath, {
      keepCase: true,
      alternateCommentMode: true,
      preferTrailingComment: true,
    });
  } catch (error) {
    const message = error instanceof Error ? error.message : String(error);
    throw new Error(`Failed to parse proto file ${absolutePath}: ${message}`);
  }

  const rawContent = fs.readFileSync(absolutePath, 'utf-8');
  const commentMap = extractProtoComments(rawContent);

  const fileName = path.basename(filePath, '.proto');
  const packageName = extractPackageName(root);

  return {
    filePath: absolutePath,
    fileName,
    packageName,
    root,
    commentMap,
  };
}

/**
 * 批量读取目录下的所有 proto 文件
 * @param options 读取选项
 * @returns ProtoFile 数组
 */
export async function readProtoFiles(options: ProtoReaderOptions): Promise<ProtoFile[]> {
  const { inputDir, include = ['**/*.proto'], exclude = [] } = options;
  const absoluteInputDir = path.resolve(inputDir);

  if (!fs.existsSync(absoluteInputDir)) {
    throw new Error(`Input directory not found: ${absoluteInputDir}`);
  }

  const protoFiles: string[] = [];

  // 递归查找 proto 文件
  function findProtoFiles(dir: string): void {
    const entries = fs.readdirSync(dir, { withFileTypes: true });

    for (const entry of entries) {
      const fullPath = path.join(dir, entry.name);

      if (entry.isDirectory()) {
        // 检查是否在排除列表中
        const relativePath = path.relative(absoluteInputDir, fullPath).replace(/\\/g, '/');
        const isExcluded = exclude.some(pattern => matchPattern(relativePath, pattern));
        if (!isExcluded) {
          findProtoFiles(fullPath);
        }
      } else if (entry.isFile() && entry.name.endsWith('.proto')) {
        const relativePath = path.relative(absoluteInputDir, fullPath).replace(/\\/g, '/');
        const isIncluded = include.some(pattern => matchPattern(relativePath, pattern));
        const isExcluded = exclude.some(pattern => matchPattern(relativePath, pattern));

        if (isIncluded && !isExcluded) {
          protoFiles.push(fullPath);
        }
      }
    }
  }

  findProtoFiles(absoluteInputDir);

  // 并行解析所有 proto 文件
  const results = await Promise.all(protoFiles.map(filePath => readProtoFile(filePath)));

  return results;
}

/**
 * 从 protobuf Root 中提取包名
 */
function extractPackageName(root: protobuf.Root): string {
  // 遍历 nested 查找包名
  for (const name of Object.keys(root.nested ?? {})) {
    const nested = root.nested?.[name];
    if (nested instanceof protobuf.Namespace && !(nested instanceof protobuf.Type)) {
      return name;
    }
  }
  return '';
}

/**
 * 简单的模式匹配（支持 * 和 **）
 */
function matchPattern(filePath: string, pattern: string): boolean {
  // 将 glob 模式转换为正则表达式
  const regexPattern = pattern
    .replace(/\./g, '\\.')
    .replace(/\*\*/g, '{{DOUBLESTAR}}')
    .replace(/\*/g, '[^/]*')
    .replace(/\{\{DOUBLESTAR\}\}/g, '.*');

  const regex = new RegExp(`^${regexPattern}$`);
  return regex.test(filePath);
}

export default {
  readProtoFile,
  readProtoFiles,
};
