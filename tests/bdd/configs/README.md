# Component Test Configurations

This directory contains JSON configuration files for component lifecycle tests.

## How to Add a New Config

1. Create a new JSON file: `{provider}-{type}.json`
2. Required fields:

```json
{
  "component_type": "string",        // e.g. "mysql", "redis", "kafka"
  "provider": "string",              // e.g. "dbm", "system", "custom"
  "instance_type": "string",         // "managed" or "imported"
  "display_name_prefix": "string",   // prefix for test instance names
  "async_deploy": boolean,           // true if deploy is async (needs polling)
  "requires_approval": boolean,      // true if external approval needed
  "delete_requires_disable": boolean, // true if must disable before destroy
  "input_values": { ... },           // input values for instance create
  "expected_output_fields": [...],   // fields expected in output_values after deploy
  "validation_tests": {              // optional: validation test parameters
    "missing_required_field": { "field": "name", "input_values": {} },
    "invalid_provider": "bad_provider",
    "invalid_instance_type": "bad_type"
  }
}
```

3. Environment variable substitution: Use `${VAR_NAME}` in string values — they will be resolved at runtime.

## Existing Configs

| File | Provider | Type | Instance Type | Notes |
|------|----------|------|--------------|-------|
| `dbm-mysql-ha.json` | DBM | MySQL HA | managed | Requires DBM approval |
| `dbm-mysql-single.json` | DBM | MySQL Single | managed | Requires DBM approval |
| `system-mysql.json` | System | MySQL (K8s) | managed | No external approval |

## Running with a Specific Config

```bash
bash .agents/skills/bkenv-bdd-test/scripts/bdd-test.sh --only component --config tests/bdd/configs/dbm-mysql-ha.json
```
