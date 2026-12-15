#!/usr/bin/env node
/**
 * Proto-Gen CLI 入口点
 * 命令行界面用于执行代码生成
 */

import { Command } from 'commander';
import * as path from 'node:path';
import chalk from 'chalk';
import { loadConfig, createConfigFromArgs, type GeneratorConfig } from './config/config-loader.js';
import { readProtoFiles, type ProtoFile } from './parser/proto-reader.js';
import { createFileWriter } from './utils/file-writer.js';
import { ApiGenerator } from './generator/api-generator.js';
import { generateTypesFile } from './generator/types-generator.js';
import { parseMessages, parseEnums } from './parser/message-parser.js';
import { parseServices } from './parser/service-parser.js';
import type { GeneratedFile } from './generator/base-generator.js';

/**
 * 主程序
 */
async function main(): Promise<void> {
  const program = new Command();

  program
    .name('proto-gen')
    .description('基于 Proto 定义的前端 API 封装生成器')
    .version('1.0.0');

  program
    .command('generate')
    .alias('gen')
    .description('生成 API 客户端代码')
    .option('-i, --input <path>', '输入 proto 文件目录')
    .option('-o, --output <path>', '输出目录')
    .option('-c, --config <path>', '配置文件路径')
    .option('-a, --adapter <type>', 'HTTP 客户端适配器类型')
    .option('-n, --naming <convention>', '命名约定 (snake_case | camelCase)')
    .option('-l, --logging', '启用请求/响应日志')
    .option('-v, --verbose', '显示详细日志')
    .option('--no-jsdoc', '禁用 JSDoc 注释生成')
    .option('--no-index', '禁用索引文件生成')
    .action(async options => {
      try {
        await runGenerate(options);
      } catch (error) {
        console.error(chalk.red('Error:'), error instanceof Error ? error.message : error);
        process.exit(1);
      }
    });

  program
    .command('init')
    .description('初始化配置文件')
    .option('-o, --output <path>', '配置文件输出路径', './protogen.config.js')
    .action(async options => {
      try {
        await runInit(options);
      } catch (error) {
        console.error(chalk.red('Error:'), error instanceof Error ? error.message : error);
        process.exit(1);
      }
    });

  program.parse(process.argv);
}

/**
 * 执行代码生成
 */
async function runGenerate(options: Record<string, unknown>): Promise<void> {
  const verbose = options.verbose === true;

  if (verbose) {
    console.log(chalk.blue('Loading configuration...'));
  }

  // 加载配置
  const configFromArgs = createConfigFromArgs({
    input: options.input as string | undefined,
    output: options.output as string | undefined,
    config: options.config as string | undefined,
    adapter: options.adapter as string | undefined,
    naming: options.naming as string | undefined,
    logging: options.logging as boolean | undefined,
  });

  const config = await loadConfig(options.config as string | undefined);

  // 合并命令行参数
  const finalConfig: GeneratorConfig = {
    ...config,
    ...configFromArgs,
    generateJsDoc: options.jsdoc !== false,
    generateIndex: options.index !== false,
  };

  if (verbose) {
    console.log(chalk.green('Configuration loaded:'));
    console.log(JSON.stringify(finalConfig, null, 2));
  }

  // 读取 proto 文件
  if (verbose) {
    console.log(chalk.blue(`\nReading proto files from: ${finalConfig.inputDir}`));
  }

  const protoFiles = await readProtoFiles({
    inputDir: finalConfig.inputDir,
    include: finalConfig.include,
    exclude: finalConfig.exclude,
  });

  if (protoFiles.length === 0) {
    console.log(chalk.yellow('No proto files found.'));
    return;
  }

  console.log(chalk.green(`Found ${protoFiles.length} proto file(s)`));

  // 生成代码
  if (verbose) {
    console.log(chalk.blue('\nGenerating code...'));
  }

  const allGeneratedFiles: GeneratedFile[] = [];

  for (const protoFile of protoFiles) {
    if (verbose) {
      console.log(chalk.gray(`  Processing: ${protoFile.fileName}.proto`));
    }

    const context = {
      config: finalConfig,
      protoFile,
      allProtoFiles: protoFiles,
    };

    // 1. 检查是否需要 google.protobuf.Empty 类型
    const services = parseServices(protoFile);
    const needsEmptyType = services.some(service =>
      service.methods.some(method =>
        method.responseType === 'google.protobuf.Empty' ||
        method.requestType === 'google.protobuf.Empty'
      )
    );

    // 2. 生成类型定义文件 (types.ts)
    const messages = parseMessages(protoFile);
    const enums = parseEnums(protoFile);

    if (messages.length > 0 || enums.length > 0 || needsEmptyType) {
      let typesContent = generateTypesFile(messages, enums, {
        includeComments: true,
        exportAll: true,
        includeEnums: true,
      });

      // 如果需要 Empty 类型，添加到文件头部
      if (needsEmptyType) {
        const headerEnd = typesContent.indexOf('// ========================================');
        const beforeHeader = typesContent.substring(0, headerEnd);
        const afterHeader = typesContent.substring(headerEnd);

        typesContent = beforeHeader +
          '// Well-known types\n' +
          'export namespace google {\n' +
          '  export namespace protobuf {\n' +
          '    /** Empty message (equivalent to void) */\n' +
          '    export interface Empty {}\n' +
          '  }\n' +
          '}\n\n' +
          afterHeader;
      }

      const serviceName = protoFile.fileName.toLowerCase();
      allGeneratedFiles.push({
        relativePath: `${serviceName}service/types.ts`,
        content: typesContent,
        type: 'types',
      });
    }

    // 3. 使用 API 生成器生成 API 方法
    const apiGenerator = new ApiGenerator(finalConfig);
    const files = apiGenerator.generate(context);

    allGeneratedFiles.push(...files);

    if (verbose) {
      console.log(chalk.gray(`  Generated ${files.length + (messages.length > 0 || enums.length > 0 || needsEmptyType ? 1 : 0)} file(s)`));
    }
  }

  // 写入文件
  if (verbose) {
    console.log(chalk.blue(`\nWriting ${allGeneratedFiles.length} file(s) to: ${finalConfig.outputDir}`));
  }

  const fileWriter = createFileWriter({
    outputDir: finalConfig.outputDir,
    overwrite: true,
    format: true,
    verbose,
  });

  const results = await fileWriter.writeFiles(allGeneratedFiles);

  // 统计结果
  const created = results.filter(r => r.success && r.created).length;
  const updated = results.filter(r => r.success && r.overwritten).length;
  const skipped = results.filter(r => r.success && r.skipped).length;
  const failed = results.filter(r => !r.success).length;

  console.log(chalk.green(`\n✓ Code generation completed!`));
  console.log(chalk.gray(`  Created: ${created} file(s)`));
  console.log(chalk.gray(`  Updated: ${updated} file(s)`));
  console.log(chalk.gray(`  Skipped (unchanged): ${skipped} file(s)`));

  if (failed > 0) {
    console.log(chalk.red(`  Failed: ${failed} file(s)`));
    for (const result of results) {
      if (!result.success) {
        console.log(chalk.red(`    - ${result.filePath}: ${result.error}`));
      }
    }
  }
}

/**
 * 初始化配置文件
 */
async function runInit(options: Record<string, unknown>): Promise<void> {
  const outputPath = path.resolve(options.output as string);

  const configTemplate = `/**
 * Proto-Gen 配置文件
 * @type {import('@bk-env-governance/proto-gen').GeneratorConfig}
 */
module.exports = {
  // 输入 proto 文件目录
  inputDir: './api/proto',

  // 输出目录
  outputDir: './frontend/src/api',

  // HTTP 客户端适配器类型
  httpAdapter: 'bk-http',

  // 字段命名约定
  namingConvention: 'snake_case',

  // 是否生成 JSDoc 注释
  generateJsDoc: true,

  // 是否生成索引文件
  generateIndex: true,

  // 是否启用日志
  enableLogging: false,

  // 包含的文件模式
  include: ['**/*.proto'],

  // 排除的文件模式
  exclude: [],

  // Timestamp 转换策略
  timestampStrategy: 'string',

  // 严格的可选字段处理
  strictOptional: true,

  // 基础 URL 配置键名
  baseUrlConfigKey: 'API_BASE_URL',
};
`;

  const fs = await import('node:fs');
  fs.writeFileSync(outputPath, configTemplate, 'utf-8');

  console.log(chalk.green(`✓ Configuration file created: ${outputPath}`));
  console.log(chalk.gray('  Edit the file to customize generation settings.'));
}

// 运行主程序
main().catch(error => {
  console.error(chalk.red('Fatal error:'), error);
  process.exit(1);
});
