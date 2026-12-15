/**
 * 文件写入工具
 * 负责将生成的代码写入文件系统
 */

import * as fs from 'node:fs';
import * as path from 'node:path';
import type { GeneratedFile } from '../generator/base-generator.js';

/**
 * 文件写入选项
 */
export interface FileWriterOptions {
  /** 输出目录 */
  outputDir: string;
  /** 是否覆盖已存在的文件 */
  overwrite?: boolean;
  /** 是否创建备份 */
  createBackup?: boolean;
  /** 是否格式化代码（使用 Prettier） */
  format?: boolean;
  /** 是否打印详细日志 */
  verbose?: boolean;
}

/**
 * 写入结果
 */
export interface WriteResult {
  /** 写入的文件路径 */
  filePath: string;
  /** 是否成功 */
  success: boolean;
  /** 错误信息 */
  error?: string;
  /** 是否为新创建的文件 */
  created: boolean;
  /** 是否覆盖了已存在的文件 */
  overwritten: boolean;
  /** 内容实质未变（忽略 Generated 时间戳），已跳过写入 */
  skipped?: boolean;
}

/** 去掉 header 中的 Generated 时间戳后再比较，避免无实质变更的文件被反复改写 */
export function normalizeForCompare(content: string): string {
  return content
    .replace(/^[ \t]*\* Generated(?: at)?:[^\n]*\n?/gm, '')
    .replace(/\r\n/g, '\n');
}

/**
 * 文件写入器类
 */
export class FileWriter {
  private options: Required<FileWriterOptions>;

  constructor(options: FileWriterOptions) {
    this.options = {
      overwrite: true,
      createBackup: false,
      format: false,
      verbose: false,
      ...options,
    };
  }

  /**
   * 写入单个文件
   */
  async writeFile(file: GeneratedFile): Promise<WriteResult> {
    const filePath = path.resolve(this.options.outputDir, file.relativePath);
    const existed = fs.existsSync(filePath);

    try {
      // 检查是否需要覆盖
      if (existed && !this.options.overwrite) {
        return {
          filePath,
          success: false,
          error: 'File already exists and overwrite is disabled',
          created: false,
          overwritten: false,
        };
      }

      // 创建备份
      if (existed && this.options.createBackup) {
        const backupPath = `${filePath}.backup`;
        fs.copyFileSync(filePath, backupPath);
        if (this.options.verbose) {
          console.log(`Created backup: ${backupPath}`);
        }
      }

      // 确保目录存在
      const dir = path.dirname(filePath);
      if (!fs.existsSync(dir)) {
        fs.mkdirSync(dir, { recursive: true });
      }

      // 格式化代码
      let content = file.content;
      if (this.options.format) {
        content = await this.formatCode(content);
      }

      // 忽略 Generated 时间戳后内容相同则跳过写入，避免无意义 dirty
      if (existed) {
        const existing = fs.readFileSync(filePath, 'utf-8');
        if (normalizeForCompare(existing) === normalizeForCompare(content)) {
          if (this.options.verbose) {
            console.log(`Skipped (unchanged): ${filePath}`);
          }
          return {
            filePath,
            success: true,
            created: false,
            overwritten: false,
            skipped: true,
          };
        }
      }

      // 写入文件
      fs.writeFileSync(filePath, content, 'utf-8');

      if (this.options.verbose) {
        const action = existed ? 'Updated' : 'Created';
        console.log(`${action}: ${filePath}`);
      }

      return {
        filePath,
        success: true,
        created: !existed,
        overwritten: existed,
        skipped: false,
      };
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      return {
        filePath,
        success: false,
        error: message,
        created: false,
        overwritten: false,
      };
    }
  }

  /**
   * 批量写入文件
   */
  async writeFiles(files: GeneratedFile[]): Promise<WriteResult[]> {
    const results: WriteResult[] = [];

    for (const file of files) {
      const result = await this.writeFile(file);
      results.push(result);
    }

    return results;
  }

  /**
   * 格式化代码（使用 Prettier）
   */
  private async formatCode(code: string): Promise<string> {
    try {
      // 尝试导入 prettier
      const prettier = await import('prettier');

      // 查找 prettier 配置
      const config = await prettier.resolveConfig(this.options.outputDir);

      // 格式化代码
      const formatted = await prettier.format(code, {
        ...config,
        parser: 'typescript',
      });

      return formatted;
    } catch (error) {
      // 如果格式化失败，返回原始代码
      if (this.options.verbose) {
        console.warn('Failed to format code:', error);
      }
      return code;
    }
  }

  /**
   * 确保目录存在
   */
  static ensureDir(dirPath: string): void {
    if (!fs.existsSync(dirPath)) {
      fs.mkdirSync(dirPath, { recursive: true });
    }
  }

  /**
   * 删除文件或目录
   */
  static remove(targetPath: string): void {
    if (!fs.existsSync(targetPath)) {
      return;
    }

    const stat = fs.statSync(targetPath);
    if (stat.isDirectory()) {
      fs.rmSync(targetPath, { recursive: true, force: true });
    } else {
      fs.unlinkSync(targetPath);
    }
  }

  /**
   * 清空目录（保留目录本身）
   */
  static cleanDir(dirPath: string): void {
    if (!fs.existsSync(dirPath)) {
      return;
    }

    const entries = fs.readdirSync(dirPath, { withFileTypes: true });
    for (const entry of entries) {
      const fullPath = path.join(dirPath, entry.name);
      if (entry.isDirectory()) {
        fs.rmSync(fullPath, { recursive: true, force: true });
      } else {
        fs.unlinkSync(fullPath);
      }
    }
  }

  /**
   * 读取文件内容
   */
  static readFile(filePath: string): string {
    if (!fs.existsSync(filePath)) {
      throw new Error(`File not found: ${filePath}`);
    }
    return fs.readFileSync(filePath, 'utf-8');
  }

  /**
   * 检查文件是否存在
   */
  static exists(filePath: string): boolean {
    return fs.existsSync(filePath);
  }

  /**
   * 获取文件修改时间
   */
  static getModifiedTime(filePath: string): Date | null {
    if (!fs.existsSync(filePath)) {
      return null;
    }
    const stat = fs.statSync(filePath);
    return stat.mtime;
  }

  /**
   * 比较两个文件的修改时间
   */
  static isNewer(file1: string, file2: string): boolean {
    const time1 = FileWriter.getModifiedTime(file1);
    const time2 = FileWriter.getModifiedTime(file2);

    if (!time1 || !time2) {
      return false;
    }

    return time1 > time2;
  }

  /**
   * 递归创建目录结构
   * @param basePath - 基础路径
   * @param structure - 目录结构（嵌套对象）
   */
  static createDirectoryStructure(basePath: string, structure: Record<string, any>): void {
    FileWriter.ensureDir(basePath);

    for (const [name, value] of Object.entries(structure)) {
      const fullPath = path.join(basePath, name);

      if (typeof value === 'object' && value !== null) {
        // 嵌套目录
        FileWriter.createDirectoryStructure(fullPath, value);
      } else {
        // 文件内容
        FileWriter.ensureDir(path.dirname(fullPath));
        if (typeof value === 'string') {
          fs.writeFileSync(fullPath, value, 'utf-8');
        }
      }
    }
  }

  /**
   * 列出目录中的所有文件
   * @param dirPath - 目录路径
   * @param recursive - 是否递归
   * @returns 文件路径列表
   */
  static listFiles(dirPath: string, recursive: boolean = false): string[] {
    if (!fs.existsSync(dirPath)) {
      return [];
    }

    const files: string[] = [];
    const entries = fs.readdirSync(dirPath, { withFileTypes: true });

    for (const entry of entries) {
      const fullPath = path.join(dirPath, entry.name);

      if (entry.isDirectory()) {
        if (recursive) {
          files.push(...FileWriter.listFiles(fullPath, true));
        }
      } else {
        files.push(fullPath);
      }
    }

    return files;
  }

  /**
   * 复制目录
   * @param src - 源目录
   * @param dest - 目标目录
   */
  static copyDir(src: string, dest: string): void {
    FileWriter.ensureDir(dest);

    const entries = fs.readdirSync(src, { withFileTypes: true });

    for (const entry of entries) {
      const srcPath = path.join(src, entry.name);
      const destPath = path.join(dest, entry.name);

      if (entry.isDirectory()) {
        FileWriter.copyDir(srcPath, destPath);
      } else {
        fs.copyFileSync(srcPath, destPath);
      }
    }
  }
}

/**
 * 创建文件写入器实例
 */
export function createFileWriter(options: FileWriterOptions): FileWriter {
  return new FileWriter(options);
}

export default {
  FileWriter,
  createFileWriter,
};
