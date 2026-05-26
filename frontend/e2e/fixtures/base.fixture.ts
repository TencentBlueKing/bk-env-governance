import { test as base } from 'playwright-bdd';

// 后端 API 基地址（docker-compose gateway）
export const API_BASE = 'http://127.0.0.1:8080';

// 直接使用 playwright-bdd 的 test，不 mock 任何数据
// 可扩展自定义 fixture（如：登录用户、预置数据）
export const test = base;
