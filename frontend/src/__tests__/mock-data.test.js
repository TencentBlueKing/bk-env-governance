import { describe, it, expect } from 'vitest';
import {
  spaces,
  environments,
  components,
  marketComponents,
  templates,
  stats,
  recentEnvs,
  envConfigs,
  healthData,
  healingData,
  collaborators,
  operationLogs,
  idleEnvs,
  archives,
  spaceSettings,
  userSearch,
} from '@/mock/index.js';

describe('Mock Data', () => {
  describe('spaces', () => {
    it('is an array with items', () => {
      expect(Array.isArray(spaces)).toBe(true);
      expect(spaces.length).toBeGreaterThan(0);
    });

    it('each space has required fields', () => {
      for (const space of spaces) {
        expect(space).toHaveProperty('id');
        expect(space).toHaveProperty('name');
        expect(space).toHaveProperty('type');
        expect(space).toHaveProperty('envCount');
        expect(space).toHaveProperty('description');
      }
    });

    it('space types are valid', () => {
      const validTypes = ['personal', 'team'];
      for (const space of spaces) {
        expect(validTypes).toContain(space.type);
      }
    });
  });

  describe('environments', () => {
    it('is an array with items', () => {
      expect(Array.isArray(environments)).toBe(true);
      expect(environments.length).toBeGreaterThan(0);
    });

    it('each environment has required fields', () => {
      for (const env of environments) {
        expect(env).toHaveProperty('id');
        expect(env).toHaveProperty('spaceId');
        expect(env).toHaveProperty('name');
        expect(env).toHaveProperty('status');
        expect(env).toHaveProperty('healthScore');
      }
    });

    it('environment statuses are valid', () => {
      const validStatuses = ['running', 'stopped', 'error'];
      for (const env of environments) {
        expect(validStatuses).toContain(env.status);
      }
    });

    it('health scores are between 0 and 100', () => {
      for (const env of environments) {
        expect(env.healthScore).toBeGreaterThanOrEqual(0);
        expect(env.healthScore).toBeLessThanOrEqual(100);
      }
    });

    it('each environment references a valid space', () => {
      const spaceIds = spaces.map(s => s.id);
      for (const env of environments) {
        expect(spaceIds).toContain(env.spaceId);
      }
    });
  });

  describe('components', () => {
    it('is an array with items', () => {
      expect(Array.isArray(components)).toBe(true);
      expect(components.length).toBeGreaterThan(0);
    });

    it('each component has required fields', () => {
      for (const comp of components) {
        expect(comp).toHaveProperty('id');
        expect(comp).toHaveProperty('name');
        expect(comp).toHaveProperty('type');
        expect(comp).toHaveProperty('version');
        expect(comp).toHaveProperty('status');
      }
    });
  });

  describe('marketComponents', () => {
    it('is an array with items', () => {
      expect(Array.isArray(marketComponents)).toBe(true);
      expect(marketComponents.length).toBeGreaterThan(0);
    });

    it('each market component has versions array', () => {
      for (const comp of marketComponents) {
        expect(Array.isArray(comp.versions)).toBe(true);
        expect(comp.versions.length).toBeGreaterThan(0);
      }
    });
  });

  describe('templates', () => {
    it('is an array with items', () => {
      expect(Array.isArray(templates)).toBe(true);
      expect(templates.length).toBeGreaterThan(0);
    });

    it('each template has components array', () => {
      for (const tpl of templates) {
        expect(tpl).toHaveProperty('name');
        expect(Array.isArray(tpl.components)).toBe(true);
        expect(tpl.components.length).toBeGreaterThan(0);
      }
    });
  });

  describe('stats', () => {
    it('has required aggregate fields', () => {
      expect(stats).toHaveProperty('totalSpaces');
      expect(stats).toHaveProperty('totalEnvs');
      expect(stats).toHaveProperty('resourceUsage');
      expect(stats).toHaveProperty('healthDistribution');
    });

    it('healthDistribution is a non-empty array', () => {
      expect(Array.isArray(stats.healthDistribution)).toBe(true);
      expect(stats.healthDistribution.length).toBeGreaterThan(0);
    });

    it('each health distribution item has name, value, color', () => {
      for (const item of stats.healthDistribution) {
        expect(item).toHaveProperty('name');
        expect(item).toHaveProperty('value');
        expect(item).toHaveProperty('color');
      }
    });
  });

  describe('recentEnvs', () => {
    it('is an array with items', () => {
      expect(Array.isArray(recentEnvs)).toBe(true);
      expect(recentEnvs.length).toBeGreaterThan(0);
    });

    it('each item has id, name, spaceName, lastAccessed', () => {
      for (const env of recentEnvs) {
        expect(env).toHaveProperty('id');
        expect(env).toHaveProperty('name');
        expect(env).toHaveProperty('spaceName');
        expect(env).toHaveProperty('lastAccessed');
      }
    });
  });

  describe('envConfigs', () => {
    it('has config for environment 101', () => {
      expect(envConfigs).toHaveProperty('101');
      const config = envConfigs[101];
      expect(config).toHaveProperty('resources');
      expect(config).toHaveProperty('envVariables');
      expect(config).toHaveProperty('networkConfig');
    });

    it('resources have cpu, memory, storage', () => {
      const res = envConfigs[101].resources;
      expect(res).toHaveProperty('cpu');
      expect(res).toHaveProperty('memory');
      expect(res).toHaveProperty('storage');
    });

    it('envVariables is a non-empty array', () => {
      expect(Array.isArray(envConfigs[101].envVariables)).toBe(true);
      expect(envConfigs[101].envVariables.length).toBeGreaterThan(0);
    });
  });

  describe('healthData', () => {
    it('has data for environments 101 and 202', () => {
      expect(healthData).toHaveProperty('101');
      expect(healthData).toHaveProperty('202');
    });

    it('each health entry has overallScore, level, dimensions, trends, alerts', () => {
      for (const key of ['101', '202']) {
        const data = healthData[key];
        expect(data).toHaveProperty('overallScore');
        expect(data).toHaveProperty('level');
        expect(Array.isArray(data.dimensions)).toBe(true);
        expect(Array.isArray(data.trends)).toBe(true);
        expect(Array.isArray(data.alerts)).toBe(true);
      }
    });
  });

  describe('healingData', () => {
    it('has data for environment 101', () => {
      expect(healingData).toHaveProperty('101');
      const data = healingData[101];
      expect(data).toHaveProperty('enabled');
      expect(data).toHaveProperty('stats');
      expect(Array.isArray(data.strategies)).toBe(true);
      expect(Array.isArray(data.records)).toBe(true);
    });
  });

  describe('collaborators', () => {
    it('has collaborators for environments 101 and 201', () => {
      expect(collaborators).toHaveProperty('101');
      expect(collaborators).toHaveProperty('201');
      expect(Array.isArray(collaborators[101])).toBe(true);
      expect(collaborators[101].length).toBeGreaterThan(0);
    });

    it('each collaborator has required fields', () => {
      for (const collab of collaborators[101]) {
        expect(collab).toHaveProperty('id');
        expect(collab).toHaveProperty('name');
        expect(collab).toHaveProperty('email');
        expect(collab).toHaveProperty('role');
      }
    });
  });

  describe('operationLogs', () => {
    it('has logs for environment 101', () => {
      expect(operationLogs).toHaveProperty('101');
      expect(Array.isArray(operationLogs[101])).toBe(true);
      expect(operationLogs[101].length).toBeGreaterThan(0);
    });

    it('each log has action, operator, time, status', () => {
      for (const log of operationLogs[101]) {
        expect(log).toHaveProperty('action');
        expect(log).toHaveProperty('operator');
        expect(log).toHaveProperty('time');
        expect(log).toHaveProperty('status');
      }
    });
  });

  describe('idleEnvs', () => {
    it('has idle environments for spaces', () => {
      expect(idleEnvs).toHaveProperty('1');
      expect(idleEnvs).toHaveProperty('2');
      expect(Array.isArray(idleEnvs[1])).toBe(true);
    });
  });

  describe('archives', () => {
    it('has archive data for spaces', () => {
      expect(archives).toHaveProperty('1');
      expect(archives).toHaveProperty('2');
      expect(Array.isArray(archives[1])).toBe(true);
    });
  });

  describe('spaceSettings', () => {
    it('has settings for spaces 1 and 2', () => {
      expect(spaceSettings).toHaveProperty('1');
      expect(spaceSettings).toHaveProperty('2');
    });

    it('each setting has quota and notifications', () => {
      for (const key of ['1', '2']) {
        const setting = spaceSettings[key];
        expect(setting).toHaveProperty('name');
        expect(setting).toHaveProperty('quota');
        expect(setting).toHaveProperty('notifications');
      }
    });
  });

  describe('userSearch', () => {
    it('is an array with users', () => {
      expect(Array.isArray(userSearch)).toBe(true);
      expect(userSearch.length).toBeGreaterThan(0);
    });

    it('each user has id, name, email, department', () => {
      for (const user of userSearch) {
        expect(user).toHaveProperty('id');
        expect(user).toHaveProperty('name');
        expect(user).toHaveProperty('email');
        expect(user).toHaveProperty('department');
      }
    });
  });
});
