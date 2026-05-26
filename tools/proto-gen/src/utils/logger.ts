/**
 * 日志记录工具
 * 提供开发模式日志记录功能
 */

/**
 * 日志级别
 */
export enum LogLevel {
  SILENT = 0,
  ERROR = 1,
  WARN = 2,
  INFO = 3,
  DEBUG = 4,
}

/**
 * 日志配置
 */
export interface LoggerConfig {
  /** 日志级别 */
  level?: LogLevel | keyof typeof LogLevel;
  /** 是否显示时间戳 */
  showTimestamp?: boolean;
  /** 是否显示日志级别 */
  showLevel?: boolean;
  /** 是否使用颜色 */
  useColors?: boolean;
  /** 日志前缀 */
  prefix?: string;
}

/**
 * 日志记录器类
 */
export class Logger {
  private level: LogLevel;
  private config: Required<LoggerConfig>;

  constructor(config: LoggerConfig = {}) {
    const parsedLevel = this.parseLevel(config.level ?? 'INFO');
    this.config = {
      level: parsedLevel,
      showTimestamp: config.showTimestamp ?? true,
      showLevel: config.showLevel ?? true,
      useColors: config.useColors ?? true,
      prefix: config.prefix || '[proto-gen]',
    };

    this.level = parsedLevel;
  }

  /**
   * 解析日志级别
   */
  private parseLevel(level: LogLevel | keyof typeof LogLevel): LogLevel {
    if (typeof level === 'number') {
      return level;
    }

    return LogLevel[level as keyof typeof LogLevel] || LogLevel.INFO;
  }

  /**
   * 格式化日志消息
   */
  private format(level: string, ...args: any[]): string {
    const parts: string[] = [];

    if (this.config.prefix) {
      parts.push(this.config.prefix);
    }

    if (this.config.showTimestamp) {
      const timestamp = new Date().toISOString();
      parts.push(`[${timestamp}]`);
    }

    if (this.config.showLevel) {
      parts.push(`[${level}]`);
    }

    parts.push(...args.map((arg) => this.stringify(arg)));

    return parts.join(' ');
  }

  /**
   * 转换为字符串
   */
  private stringify(value: any): string {
    if (typeof value === 'string') {
      return value;
    }

    if (value instanceof Error) {
      return value.stack || value.message;
    }

    try {
      return JSON.stringify(value, null, 2);
    } catch {
      return String(value);
    }
  }

  /**
   * 应用颜色
   */
  private colorize(text: string, color: string): string {
    if (!this.config.useColors) {
      return text;
    }

    const colors: Record<string, string> = {
      reset: '\x1b[0m',
      red: '\x1b[31m',
      yellow: '\x1b[33m',
      blue: '\x1b[34m',
      gray: '\x1b[90m',
      green: '\x1b[32m',
    };

    return `${colors[color] || ''}${text}${colors.reset}`;
  }

  /**
   * 调试日志
   */
  debug(...args: any[]): void {
    if (this.level >= LogLevel.DEBUG) {
      const message = this.format('DEBUG', ...args);
      console.debug(this.colorize(message, 'gray'));
    }
  }

  /**
   * 信息日志
   */
  info(...args: any[]): void {
    if (this.level >= LogLevel.INFO) {
      const message = this.format('INFO', ...args);
      console.info(this.colorize(message, 'blue'));
    }
  }

  /**
   * 警告日志
   */
  warn(...args: any[]): void {
    if (this.level >= LogLevel.WARN) {
      const message = this.format('WARN', ...args);
      console.warn(this.colorize(message, 'yellow'));
    }
  }

  /**
   * 错误日志
   */
  error(...args: any[]): void {
    if (this.level >= LogLevel.ERROR) {
      const message = this.format('ERROR', ...args);
      console.error(this.colorize(message, 'red'));
    }
  }

  /**
   * 成功日志
   */
  success(...args: any[]): void {
    if (this.level >= LogLevel.INFO) {
      const message = this.format('SUCCESS', ...args);
      console.log(this.colorize(message, 'green'));
    }
  }

  /**
   * 分组开始
   */
  group(label: string): void {
    if (this.level >= LogLevel.INFO) {
      console.group(this.colorize(label, 'blue'));
    }
  }

  /**
   * 分组结束
   */
  groupEnd(): void {
    if (this.level >= LogLevel.INFO) {
      console.groupEnd();
    }
  }

  /**
   * 表格输出
   */
  table(data: any): void {
    if (this.level >= LogLevel.INFO) {
      console.table(data);
    }
  }

  /**
   * 计时开始
   */
  time(label: string): void {
    if (this.level >= LogLevel.DEBUG) {
      console.time(this.colorize(label, 'blue'));
    }
  }

  /**
   * 计时结束
   */
  timeEnd(label: string): void {
    if (this.level >= LogLevel.DEBUG) {
      console.timeEnd(this.colorize(label, 'blue'));
    }
  }

  /**
   * 设置日志级别
   */
  setLevel(level: LogLevel | keyof typeof LogLevel): void {
    this.level = this.parseLevel(level);
    this.config.level = this.level;
  }

  /**
   * 获取当前日志级别
   */
  getLevel(): LogLevel {
    return this.level;
  }

  /**
   * 是否启用调试
   */
  isDebugEnabled(): boolean {
    return this.level >= LogLevel.DEBUG;
  }

  /**
   * 是否启用信息
   */
  isInfoEnabled(): boolean {
    return this.level >= LogLevel.INFO;
  }
}

/**
 * 默认日志实例
 */
export const logger = new Logger({
  level: process.env.NODE_ENV === 'development' ? 'DEBUG' : 'INFO',
  showTimestamp: true,
  showLevel: true,
  useColors: true,
});

/**
 * 创建日志实例
 */
export function createLogger(config?: LoggerConfig): Logger {
  return new Logger(config);
}

/**
 * 进度条
 */
export class ProgressBar {
  private current: number = 0;
  private total: number;
  private width: number;
  private label: string;

  constructor(total: number, width: number = 40, label: string = 'Progress') {
    this.total = total;
    this.width = width;
    this.label = label;
  }

  /**
   * 更新进度
   */
  update(current: number): void {
    this.current = current;
    this.render();
  }

  /**
   * 增加进度
   */
  increment(amount: number = 1): void {
    this.current += amount;
    this.render();
  }

  /**
   * 渲染进度条
   */
  private render(): void {
    const percent = Math.min(100, Math.floor((this.current / this.total) * 100));
    const filled = Math.floor((this.current / this.total) * this.width);
    const empty = this.width - filled;

    const bar = '█'.repeat(filled) + '░'.repeat(empty);
    const text = `${this.label}: [${bar}] ${percent}% (${this.current}/${this.total})`;

    // 清除当前行并重新输出
    process.stdout.clearLine(0);
    process.stdout.cursorTo(0);
    process.stdout.write(text);

    // 完成后换行
    if (this.current >= this.total) {
      process.stdout.write('\n');
    }
  }

  /**
   * 完成
   */
  complete(): void {
    this.current = this.total;
    this.render();
  }
}

export default {
  Logger,
  logger,
  createLogger,
  LogLevel,
  ProgressBar,
};
