# 输出模式

本规范定义了 pyscn 生成的 JSON、YAML 和 CSV 输出结构。当前的 `pyscn analyze` JSON/YAML 契约为 `schema_version: 2`。字段名称、类型和语义在同一模式版本内保持稳定。

## 稳定性约定

| 保证               | 范围                                                                              |
| ------------------ | --------------------------------------------------------------------------------- |
| 稳定               | 字段名称、字段类型、字段语义、枚举值                                              |
| 可能变更           | 对象内的字段顺序、数组元素的顺序、新字段的添加                                    |
| 破坏性变更         | 字段的删除或重命名、字段类型的更改、枚举值的删除                                  |

包括语义变更在内的破坏性变更会提升 `schema_version`。使用方必须忽略未知字段。在版本 2 中，`summary.code_duplication_percentage` 表示克隆覆盖的不重复源码行百分比，替代版本 1 的片段比率。

<!-- Field naming note: every object key in `pyscn analyze` JSON/YAML is snake_case. Releases up to 1.29.1 emitted Go-style PascalCase inside `complexity`, `cbo`, `lcom`, and `system`, and lowerCamelCase inside the `config` objects of `cbo`, `lcom`, and `community_analysis`; both were renamed to snake_case. -->

## 顶层结构（`pyscn analyze`）

JSON 和 YAML 输出序列化 `domain/analyze.go` 中定义的 `AnalyzeResponse` Go 结构体。顶层键为：

```json
{
  "complexity":    { /* ComplexityResponse, present when enabled */ },
  "dead_code":     { /* DeadCodeResponse, present when enabled */ },
  "clone":         { /* CloneResponse, present when enabled */ },
  "cbo":           { /* CBOResponse, present when enabled */ },
  "lcom":          { /* LCOMResponse, present when enabled */ },
  "system":        { /* SystemAnalysisResponse, present when deps/arch enabled */ },
  "mock_data":     { /* MockDataResponse, present when enabled */ },
  "suggestions":   [ /* Suggestion array, omitted when empty */ ],
  "summary":       { /* AnalyzeSummary, always present */ },
  "schema_version": 2,
  "generated_at":  "2026-04-14T10:18:23Z",
  "duration_ms":   2347,
  "version":       "0.14.0"
}
```

| 字段          | 类型              | 说明                                                   | 稳定性    |
| ------------- | ----------------- | ------------------------------------------------------ | --------- |
| `complexity`  | object \| absent  | 复杂度分析运行时存在。                                 | 稳定      |
| `dead_code`   | object \| absent  | 死代码分析运行时存在。                                 | 稳定      |
| `clone`       | object \| absent  | 克隆检测运行时存在。                                   | 稳定      |
| `cbo`         | object \| absent  | CBO 分析运行时存在。                                   | 稳定      |
| `lcom`        | object \| absent  | LCOM 分析运行时存在。                                  | 稳定      |
| `system`      | object \| absent  | 依赖或架构分析运行时存在。                             | 稳定      |
| `mock_data`   | object \| absent  | 模拟数据检测运行时存在。                               | 稳定      |
| `suggestions` | array \| absent   | 衍生建议。为空时省略。                                 | 稳定      |
| `summary`     | object            | 始终存在。见 [`summary`](#summary-object)。            | 稳定      |
| `schema_version` | integer        | 报告契约版本，当前为 `2`。                          | 稳定      |
| `generated_at`| string (RFC 3339) | 分析完成时间。                                         | 稳定      |
| `duration_ms` | integer           | 总分析耗时（毫秒）。                                   | 稳定      |
| `version`     | string            | pyscn 语义版本号。                                     | 稳定      |

## `summary` 对象 { #summary-object }

对应 `domain.AnalyzeSummary`。当对应分析器未启用时，所有数值计数器默认为 `0`。所有字段始终存在。

### 文件统计

| 字段             | 类型    | 说明                                     |
| ---------------- | ------- | ---------------------------------------- |
| `total_files`    | integer | 发现的 Python 文件数。                   |
| `analyzed_files` | integer | 成功分析的文件数。                       |
| `skipped_files`  | integer | 因无法读取或解析而被丢弃的文件数。非零表示下面的所有评分覆盖的文件少于 `total_files`。 |

### 分析器状态标志

| 字段                 | 类型    | 说明                                                   |
| -------------------- | ------- | ------------------------------------------------------ |
| `complexity_enabled` | boolean | 复杂度分析产生结果时为 `true`。                        |
| `dead_code_enabled`  | boolean | 死代码分析产生结果时为 `true`。                        |
| `clone_enabled`      | boolean | 克隆检测产生结果时为 `true`。                          |
| `cbo_enabled`        | boolean | CBO 分析产生结果时为 `true`。                          |
| `lcom_enabled`       | boolean | LCOM 分析产生结果时为 `true`。                         |
| `deps_enabled`       | boolean | 依赖分析产生结果时为 `true`。                          |
| `arch_enabled`       | boolean | 架构验证产生结果时为 `true`。                          |
| `mock_data_enabled`  | boolean | 模拟数据检测产生结果时为 `true`。                      |

### 复杂度指标

| 字段                                  | 类型    | 说明                                     |
| ------------------------------------- | ------- | ---------------------------------------- |
| `total_functions`                     | integer | 分析的函数总数。                         |
| `total_class_scopes`                  | integer | 分析的类执行作用域总数。                 |
| `average_complexity`                  | number  | 平均圈复杂度。无函数时为 `0`。           |
| `high_complexity_count`               | integer | 复杂度 > 10（中等阈值）的函数数。       |
| `max_class_complexity`                | integer | 类作用域的最大圈复杂度。                 |
| `max_class_cognitive_complexity`      | integer | 类作用域的最大认知复杂度。               |
| `max_class_nesting_depth`             | integer | 类作用域的最大嵌套深度。                 |
| `high_complexity_class_scope_count`   | integer | 被归为高风险的类作用域数。               |

### 死代码指标

| 字段                 | 类型    | 说明                                 |
| -------------------- | ------- | ------------------------------------ |
| `dead_code_count`    | integer | 发现总数。                           |
| `critical_dead_code` | integer | 严重性为 `critical` 的发现数。       |
| `warning_dead_code`  | integer | 严重性为 `warning` 的发现数。        |
| `info_dead_code`     | integer | 严重性为 `info` 的发现数。           |

### 克隆指标

| 字段                          | 类型    | 说明                                              |
| ----------------------------- | ------- | ------------------------------------------------- |
| `total_clones`                | integer | 被识别为克隆的独立代码片段数。                    |
| `clone_pairs`                 | integer | 克隆对的数量。                                    |
| `clone_groups`                | integer | 克隆组的数量。                                    |
| `code_duplication_percentage` | number  | 已分析源码行中被克隆覆盖的百分比，`0`–`100`。 |

### CBO 指标

| 字段                      | 类型    | 说明                                              |
| ------------------------- | ------- | ------------------------------------------------- |
| `cbo_classes`             | integer | 分析的类总数。                                    |
| `high_coupling_classes`   | integer | CBO > 7 的类数。                                  |
| `medium_coupling_classes` | integer | 3 < CBO ≤ 7 的类数。                              |
| `average_coupling`        | number  | 平均 CBO 值。                                     |

### LCOM 指标

| 字段                  | 类型    | 说明                                 |
| --------------------- | ------- | ------------------------------------ |
| `lcom_classes`        | integer | 分析的类总数。                       |
| `high_lcom_classes`   | integer | LCOM4 > 5 的类数。                   |
| `medium_lcom_classes` | integer | 2 < LCOM4 ≤ 5 的类数。               |
| `average_lcom`        | number  | 平均 LCOM4 值。                      |

### 依赖指标

| 字段                           | 类型    | 说明                                                   |
| ------------------------------ | ------- | ------------------------------------------------------ |
| `deps_total_modules`           | integer | 分析的模块总数。                                       |
| `deps_modules_in_cycles`       | integer | 参与至少一个循环依赖的模块数。                         |
| `deps_max_depth`               | integer | 最长依赖链长度。                                       |
| `deps_main_sequence_deviation` | number  | 与 Martin 主序列的平均偏差，`0`–`1`。                  |

### 架构指标

| 字段              | 类型   | 说明                                                      |
| ----------------- | ------ | --------------------------------------------------------- |
| `arch_compliance` | number | 架构合规率，`0`–`1`。按严重度加权（`error × 5 + warning × 1`）；分子参见 `system.ArchitectureAnalysis.WeightedViolations`。 |

### 模拟数据指标

| 字段                    | 类型    | 说明                                        |
| ----------------------- | ------- | ------------------------------------------- |
| `mock_data_count`       | integer | 模拟数据发现总数。                          |
| `mock_data_error_count` | integer | error 严重性的发现数。                      |
| `mock_data_warning_count` | integer | warning 严重性的发现数。                  |
| `mock_data_info_count`  | integer | info 严重性的发现数。                       |

### 健康评分

| 字段                 | 类型    | 说明                                                       |
| -------------------- | ------- | ---------------------------------------------------------- |
| `health_score`       | integer | 综合评分，`0`–`100`。见[健康评分](health-score.md)。       |
| `grade`              | string  | 等级字母。取值：`A`、`B`、`C`、`D`、`F`、`N/A`。           |
| `complexity_score`   | integer | 分类评分，`0`–`100`。                                      |
| `dead_code_score`    | integer | 分类评分，`0`–`100`。                                      |
| `duplication_score`  | integer | 分类评分，`0`–`100`。                                      |
| `coupling_score`     | integer | 分类评分，`0`–`100`。                                      |
| `cohesion_score`     | integer | 分类评分，`0`–`100`。                                      |
| `dependency_score`   | integer | 分类评分，`0`–`100`。                                      |
| `architecture_score` | integer | 分类评分，`0`–`100`。                                      |

## `complexity` 对象

对应 `domain.ComplexityResponse`。

```json
{
  "functions": [ /* FunctionComplexity array */ ],
  "class_scopes": [ /* FunctionComplexity array; omitted when empty */ ],
  "summary": { /* ComplexitySummary */ },
  "raw_metrics": [ /* RawMetrics array, present when computed */ ],
  "raw_metrics_summary": { /* RawMetricsSummary, present when computed */ },
  "warnings": [ "..." ],
  "errors": [ "..." ],
  "generated_at": "2026-04-14T10:18:23Z",
  "version": "0.14.0",
  "config": null
}
```

### `functions[]` 和 `class_scopes[]` 元素（`FunctionComplexity`）

| 字段             | 类型      | 说明                                                  |
| -------------- | ------- | --------------------------------------------------- |
| `name`         | string  | 限定作用域名。模块级代码为 `<module>`。                         |
| `scope_kind`   | string  | 必需的执行所有者：`module`、`function` 或 `class`。             |
| `file_path`    | string  | 源文件路径。                                              |
| `start_line`   | integer | 从 1 开始的起始行。                                         |
| `start_column` | integer | 从 0 开始的起始列。                                         |
| `end_line`     | integer | 从 1 开始的结束行。                                         |
| `metrics`      | object  | 见 [`ComplexityMetrics`](#complexitymetrics-object)。 |
| `risk_level`   | string  | 取值：`low`、`medium`、`high`。                           |

### `ComplexityMetrics` 对象 { #complexitymetrics-object }

| 字段                     | 类型      | 说明                         |
| ---------------------- | ------- | -------------------------- |
| `complexity`           | integer | McCabe 圈复杂度。               |
| `cognitive_complexity` | integer | 认知复杂度（SonarQube 风格）。       |
| `nodes`                | integer | CFG 节点数。                   |
| `edges`                | integer | CFG 边数。                    |
| `nesting_depth`        | integer | 最大嵌套深度。                    |
| `if_statements`        | integer | `if` 语句数。                  |
| `loop_statements`      | integer | `for`/`while` 循环数。         |
| `exception_handlers`   | integer | `except` 子句数。              |
| `switch_cases`         | integer | `match` 分支数（Python 3.10+）。 |

### `summary` 对象（`ComplexitySummary`）

| 字段                               | 类型    | 说明                                                         |
| ---------------------------------- | ------- | ------------------------------------------------------------ |
| `total_functions`                  | integer | 分析的模块与函数作用域总数。                                 |
| `total_class_scopes`               | integer | 分析的可执行类套件总数。                                     |
| `functions_parsed`                 | integer | 已弃用。始终等于 `total_functions`，仅为兼容性保留，将来会移除。 |
| `average_complexity`               | number  | 模块与函数作用域 `complexity` 的算术平均值。                  |
| `average_cognitive_complexity`     | number  | 模块与函数作用域 `cognitive_complexity` 的算术平均值。        |
| `average_nesting_depth`            | number  | 模块与函数作用域 `nesting_depth` 的算术平均值。               |
| `max_complexity`                   | integer | 模块与函数作用域中的最高复杂度。                             |
| `min_complexity`                   | integer | 模块与函数作用域中的最低复杂度。                             |
| `max_class_complexity`             | integer | 类套件的最大圈复杂度。                                       |
| `max_class_cognitive_complexity`   | integer | 类套件的最大认知复杂度。                                     |
| `max_class_nesting_depth`          | integer | 类套件的最大嵌套深度。                                       |
| `high_risk_class_scopes`           | integer | 被归为高风险的类套件数。                                     |
| `files_analyzed`                   | integer | 成功解析并计入上述指标的文件数。                             |
| `total_files`                      | integer | 本次请求覆盖的文件数，无论是否解析成功。                     |
| `skipped_files`                    | integer | 因无法读取或解析而被丢弃的文件数。其内容不包含在上述任何指标中。 |
| `low_risk_functions`               | integer | `risk_level = low` 的模块与函数作用域数。                    |
| `medium_risk_functions`            | integer | `risk_level = medium` 的模块与函数作用域数。                 |
| `high_risk_functions`              | integer | `risk_level = high` 的模块与函数作用域数。                   |
| `complexity_distribution`          | object  | 仅函数的复杂度区间（字符串）到数量（整数）的直方图，或 `null`。 |

类作用域指标是增量指标：添加类作用域不会改变既有函数集合、计数、平均值、极值、分布、模块或目录汇总，也不会改变健康评分。

### `raw_metrics[]` 元素（`RawMetrics`）

| 字段              | 类型    | 说明                                        |
| ----------------- | ------- | ------------------------------------------- |
| `file_path`       | string  | 源文件路径。                                |
| `sloc`            | integer | 源代码行数（非空行、非注释行）。            |
| `lloc`            | integer | 逻辑代码行数。                              |
| `comment_lines`   | integer | 包含注释的行数。                            |
| `docstring_lines` | integer | 文档字符串内的行数。                        |
| `blank_lines`     | integer | 空行或仅含空白的行数。                      |
| `total_lines`     | integer | 物理总行数。                                |
| `comment_ratio`   | number  | `(comment_lines + docstring_lines) / total_lines`，`0`–`1`。 |


## `dead_code` 对象

对应 `domain.DeadCodeResponse`。全部使用 snake_case 字段名。

```json
{
  "files": [ /* FileDeadCode array */ ],
  "summary": { /* DeadCodeSummary */ },
  "warnings": null,
  "errors": null,
  "generated_at": "",
  "version": "",
  "config": null
}
```

### `files[]` 元素（`FileDeadCode`）

| 字段                | 类型    | 说明                                   |
| ------------------- | ------- | -------------------------------------- |
| `file_path`         | string  | 源文件路径。                           |
| `functions`             | array          | 每个函数的结果。既有字段，仅限函数。 |
| `class_scopes`          | array \| absent | 可执行类套件结果。使用与 `functions` 相同的行模型。 |
| `total_findings`        | integer        | 此文件中函数和类作用域的发现总数。 |
| `total_functions`       | integer        | 分析的函数数。既有字段，仅限函数。 |
| `affected_functions`    | integer        | 至少有一个发现的函数数。既有字段，仅限函数。 |
| `total_class_scopes`    | integer        | 分析的可执行类套件数。 |
| `affected_class_scopes` | integer        | 至少有一个发现的可执行类套件数。 |
| `dead_code_ratio`       | number         | 两个作用域集合中的死代码块 / 总块数，`0`–`1`。 |

### `files[].functions[]` 和 `files[].class_scopes[]` 元素（`FunctionDeadCode`）

| 字段              | 类型    | 说明                                 |
| ----------------- | ------- | ------------------------------------ |
| `name`            | string  | 函数名或类名。                       |
| `scope_kind`      | string  | 必需的执行所有者：`functions` 中为 `function`，`class_scopes` 中为 `class`。 |
| `file_path`       | string  | 源文件路径。                         |
| `findings`        | array   | 此执行作用域中的发现（见下文）。     |
| `total_blocks`    | integer | 此作用域中的 CFG 块总数。            |
| `dead_blocks`     | integer | 不可达的 CFG 块数。                  |
| `reachable_ratio` | number  | `(total_blocks - dead_blocks) / total_blocks`，`0`–`1`。 |
| `critical_count`  | integer | 严重性为 `critical` 的发现数。       |
| `warning_count`   | integer | 严重性为 `warning` 的发现数。        |
| `info_count`      | integer | 严重性为 `info` 的发现数。           |

### `findings[]` 元素（`DeadCodeFinding`）

| 字段            | 类型    | 说明                                                  |
| --------------- | ------- | ----------------------------------------------------- |
| `location`      | object  | 见 [`DeadCodeLocation`](#deadcodelocation-object)。   |
| `function_name` | string  | 所在执行作用域名（历史字段名）。                      |
| `scope_kind`    | string  | 必需的执行所有者：`function` 或 `class`。             |
| `code`          | string  | 死代码片段。                                          |
| `reason`        | string  | 分类 — 见下方枚举。                                   |
| `severity`      | string  | 取值：`critical`、`warning`、`info`。                 |
| `description`   | string  | 人类可读的描述。                                      |
| `context`       | array of string \| absent | 周围的源代码行。使用 `--show-context` 时存在。 |
| `block_id`      | string \| absent | CFG 块标识符。                                 |

`reason` 枚举值：

| 值                    | 含义                                         |
| --------------------- | -------------------------------------------- |
| `after_return`        | `return` 语句之后的代码。                    |
| `after_break`         | `break` 语句之后的代码。                     |
| `after_continue`      | `continue` 语句之后的代码。                  |
| `after_raise`         | `raise` 语句之后的代码。                     |
| `unreachable_branch`  | 永远不会执行的条件分支。                     |

### `DeadCodeLocation` 对象 { #deadcodelocation-object }

| 字段           | 类型    | 说明               |
| -------------- | ------- | ------------------ |
| `file_path`    | string  | 源文件路径。       |
| `start_line`   | integer | 从 1 开始的起始行。|
| `end_line`     | integer | 从 1 开始的结束行。|
| `start_column` | integer | 从 0 开始的起始列。|
| `end_column`   | integer | 从 0 开始的结束列。|

### `summary` 对象（`DeadCodeSummary`）

| 字段                       | 类型    | 说明                                     |
| -------------------------- | ------- | ---------------------------------------- |
| `total_files`              | integer | 分析的文件数。                           |
| `total_functions`          | integer | 分析的函数数。                           |
| `total_findings`           | integer | 所有文件中函数和类作用域的发现总数。     |
| `files_with_dead_code`     | integer | 至少有一个发现的文件数。                 |
| `functions_with_dead_code` | integer | 至少有一个发现的函数数。                 |
| `total_class_scopes`       | integer | 分析的可执行类套件数。                   |
| `class_scopes_with_dead_code` | integer | 至少有一个发现的可执行类套件数。      |
| `critical_findings`        | integer | 严重性为 `critical` 的发现数。           |
| `warning_findings`         | integer | 严重性为 `warning` 的发现数。            |
| `info_findings`            | integer | 严重性为 `info` 的发现数。               |
| `findings_by_reason`       | object \| null | 按 `reason` 值分组的直方图。       |
| `total_blocks`             | integer | 函数和类作用域的 CFG 块总数。            |
| `dead_blocks`              | integer | 两个集合中不可达的 CFG 块总数。          |
| `overall_dead_ratio`       | number  | `dead_blocks / total_blocks`，`0`–`1`。  |

## `clone` 对象

对应 `domain.CloneResponse`。全部使用 snake_case 字段名。

```json
{
  "clones": [ /* Clone array, or null */ ],
  "clone_pairs": [ /* ClonePair array, or null */ ],
  "clone_groups": [ /* CloneGroup array, or null */ ],
  "statistics": { /* CloneStatistics */ },
  "duration_ms": 123,
  "success": true,
  "error": ""
}
```

### `clones[]` 元素（`Clone`）

| 字段         | 类型    | 说明                                                 |
| ------------ | ------- | ---------------------------------------------------- |
| `id`         | integer | 克隆标识符，在响应内唯一。                           |
| `type`       | integer | 克隆类型（整数）：`1`、`2`、`3` 或 `4`。            |
| `location`   | object  | 见 [`CloneLocation`](#clonelocation-object)。        |
| `content`    | string  | 原始源代码文本。仅在设置 `--show-content` 时存在。   |
| `hash`       | string  | 指纹哈希（算法取决于克隆类型）。                     |
| `size`       | integer | AST 节点数。                                         |
| `line_count` | integer | 片段的行数。                                         |
| `complexity` | integer | 片段的圈复杂度。                                     |

`type` 枚举值（整数）：

| 值    | 含义                                                         |
| ----- | ------------------------------------------------------------ |
| `1`   | Type-1：除空白/注释外完全相同。                              |
| `2`   | Type-2：语法相同，但标识符/字面量不同。                      |
| `3`   | Type-3：结构相似但有修改。                                   |
| `4`   | Type-4：语义等价，语法不同。                                 |

### `CloneLocation` 对象 { #clonelocation-object }

| 字段         | 类型    | 说明               |
| ------------ | ------- | ------------------ |
| `file_path`  | string  | 源文件路径。       |
| `start_line` | integer | 从 1 开始的起始行。|
| `end_line`   | integer | 从 1 开始的结束行。|
| `start_col`  | integer | 从 0 开始的起始列。|
| `end_col`    | integer | 从 0 开始的结束列。|

### `clone_pairs[]` 元素（`ClonePair`）

| 字段         | 类型    | 说明                                           |
| ------------ | ------- | ---------------------------------------------- |
| `id`         | integer | 克隆对标识符。                                 |
| `clone1`     | object  | 第一个克隆（`Clone` 对象）。                   |
| `clone2`     | object  | 第二个克隆（`Clone` 对象）。                   |
| `similarity` | number  | 相似度评分，`0`–`1`。                          |
| `distance`   | number  | 树编辑距离（Type-3）或 `0`。                   |
| `type`       | integer | 克隆类型（与 `clones[].type` 相同的枚举）。    |
| `confidence` | number  | 检测器置信度，`0`–`1`。                        |

### `clone_groups[]` 元素（`CloneGroup`）

| 字段         | 类型    | 说明                                           |
| ------------ | ------- | ---------------------------------------------- |
| `id`         | integer | 组标识符。                                     |
| `clones`     | array   | 成员 `Clone` 对象。                            |
| `type`       | integer | 主要克隆类型。                                 |
| `similarity` | number  | 代表性相似度，`0`–`1`。                        |
| `size`       | integer | 成员数量（`len(clones)`）。                    |

### `statistics` 对象（`CloneStatistics`）

| 字段                 | 类型    | 说明                                             |
| -------------------- | ------- | ------------------------------------------------ |
| `total_fragments`    | integer | 提取的所有片段（函数、类等）。                   |
| `duplicated_fragments` | integer | 参与已检测克隆关系的片段数，在 `min_similarity`/`max_similarity` 输出过滤之前统计。与 `total_fragments` 共享同一总体。 |
| `duplicated_lines` | integer | 展示过滤之前，计入评分的克隆所覆盖的不重复源码行数；是 `code_duplication_percentage` 的分子。 |
| `total_clones`       | integer | 被分类为克隆的片段数（输出过滤之后）。           |
| `total_clone_pairs`  | integer | 检测到的克隆对数。                               |
| `total_clone_groups` | integer | 组的数量。                                       |
| `clones_by_type`     | object \| null | 按类型标签（`Type-1`…`Type-4`）到数量的映射。 |
| `average_similarity` | number  | 所有克隆对的平均相似度，`0`–`1`。                |
| `lines_analyzed`     | integer | 被考虑的源代码总行数。                           |
| `nodes_analyzed`     | integer | 被考虑的 AST 节点总数。                          |
| `files_analyzed`     | integer | 贡献了片段的不同文件数。                         |

`CloneResponse` 的其他字段：

| 字段          | 类型    | 说明                                       |
| ------------- | ------- | ------------------------------------------ |
| `duration_ms` | integer | 克隆检测耗时（毫秒）。                    |
| `success`     | boolean | 正常完成时为 `true`。                      |
| `error`       | string \| absent | `success=false` 时的错误信息。    |
| `errors`      | array \| absent  | 单个文件的失败。此处列出的文件在运行本身成功的情况下被跳过，其内容不包含在 `statistics` 中。 |

## `cbo` 对象

对应 `domain.CBOResponse`。

```json
{
  "classes": [ /* ClassCoupling array */ ],
  "summary": { /* CBOSummary */ },
  "warnings": null,
  "errors": null,
  "generated_at": "",
  "version": "",
  "config": null
}
```

### `classes[]` 元素（`ClassCoupling`）

| 字段             | 类型                      | 说明                                    |
| -------------- | ----------------------- | ------------------------------------- |
| `name`         | string                  | 类名。                                   |
| `file_path`    | string                  | 源文件路径。                                |
| `start_line`   | integer                 | 从 1 开始的起始行。                           |
| `end_line`     | integer                 | 从 1 开始的结束行。                           |
| `metrics`      | object                  | 见 [`CBOMetrics`](#cbometrics-object)。 |
| `risk_level`   | string                  | 取值：`low`、`medium`、`high`。             |
| `is_abstract`  | boolean                 | 抽象类时为 `true`。                         |
| `base_classes` | array of string \| null | 直接基类。                                 |

### `CBOMetrics` 对象 { #cbometrics-object }

| 字段                              | 类型                      | 说明               |
| ------------------------------- | ----------------------- | ---------------- |
| `coupling_count`                | integer                 | CBO 值：此类依赖的不同类数。 |
| `inheritance_dependencies`      | integer                 | 来自基类的依赖数。        |
| `type_hint_dependencies`        | integer                 | 来自类型注解的依赖数（仅供参考，不计入 `coupling_count`）。 |
| `instantiation_dependencies`    | integer                 | 来自对象实例化的依赖数。     |
| `attribute_access_dependencies` | integer                 | 来自方法调用和属性访问的依赖数。 |
| `import_dependencies`           | integer                 | 来自显式导入的依赖数。      |
| `dependent_classes`             | array of string \| null | 耦合类的名称。          |

### `summary` 对象（`CBOSummary`）

| 字段                           | 类型                      | 说明                                 |
| ---------------------------- | ----------------------- | ---------------------------------- |
| `total_classes`              | integer                 | 分析的类总数。                            |
| `average_cbo`                | number                  | 平均 CBO。                            |
| `max_cbo`                    | integer                 | 观测到的最大 CBO。                        |
| `min_cbo`                    | integer                 | 观测到的最小 CBO。                        |
| `classes_analyzed`           | integer                 | 具有有效指标的类数。                         |
| `files_analyzed`             | integer                 | 贡献了至少一个类的文件数。                      |
| `low_risk_classes`           | integer                 | CBO ≤ 低阈值（默认 `3`）的类数。              |
| `medium_risk_classes`        | integer                 | 低 < CBO ≤ 中等阈值的类数。                 |
| `high_risk_classes`          | integer                 | CBO > 中等阈值（默认 `7`）的类数。             |
| `cbo_distribution`           | object \| null          | 按区间标签到数量的直方图。                      |
| `most_coupled_classes`       | array \| null           | 按 CBO 排名的前 10 个类（`ClassCoupling`）。 |
| `most_depended_upon_classes` | array of string \| null | 入度最高的类。                            |

## `lcom` 对象

对应 `domain.LCOMResponse`。

```json
{
  "classes": [ /* ClassCohesion array */ ],
  "summary": { /* LCOMSummary */ },
  "warnings": null,
  "errors": null,
  "generated_at": "",
  "version": "",
  "config": null
}
```

### `classes[]` 元素（`ClassCohesion`）

| 字段           | 类型      | 说明                                      |
| ------------ | ------- | --------------------------------------- |
| `name`       | string  | 类名。                                     |
| `file_path`  | string  | 源文件路径。                                  |
| `start_line` | integer | 从 1 开始的起始行。                             |
| `end_line`   | integer | 从 1 开始的结束行。                             |
| `metrics`    | object  | 见 [`LCOMMetrics`](#lcommetrics-object)。 |
| `risk_level` | string  | 取值：`low`、`medium`、`high`。               |

### `LCOMMetrics` 对象 { #lcommetrics-object }

| 字段                   | 类型                               | 说明                                                                                                             |
| -------------------- | -------------------------------- | -------------------------------------------------------------------------------------------------------------- |
| `lcom4`              | integer                          | 方法-变量图中的连通分量数。                                                                                                 |
| `total_methods`      | integer                          | 类中的所有方法数。                                                                                                      |
| `excluded_methods`   | integer                          | 从 LCOM4 图中排除的方法（`@classmethod`、`@staticmethod`、`@abstractmethod`，以及构造函数 `__init__`、`__new__`、`__post_init__`）。 |
| `instance_variables` | integer                          | 访问的不同 `self.x` 变量数。                                                                                            |
| `method_groups`      | array of array of string \| null | 按连通分量分组的方法名。                                                                                                   |

### `summary` 对象（`LCOMSummary`）

| 字段                       | 类型             | 说明                                   |
| ------------------------ | -------------- | ------------------------------------ |
| `total_classes`          | integer        | 分析的类数。                               |
| `average_lcom`           | number         | 平均 LCOM4。                            |
| `max_lcom`               | integer        | 观测到的最大 LCOM4。                        |
| `min_lcom`               | integer        | 观测到的最小 LCOM4。                        |
| `classes_analyzed`       | integer        | 具有有效指标的类数。                           |
| `files_analyzed`         | integer        | 贡献了至少一个类的文件数。                        |
| `low_risk_classes`       | integer        | LCOM4 ≤ 低阈值（默认 `2`）的类数。              |
| `medium_risk_classes`    | integer        | 低 < LCOM4 ≤ 中等阈值的类数。                 |
| `high_risk_classes`      | integer        | LCOM4 > 中等阈值（默认 `5`）的类数。             |
| `lcom_distribution`      | object \| null | 按区间标签到数量的直方图。                        |
| `least_cohesive_classes` | array \| null  | 按 LCOM4 排名的前 10 个类（`ClassCohesion`）。 |

## `system` 对象

对应 `domain.SystemAnalysisResponse`。

```json
{
  "dependency_analysis":   { /* DependencyAnalysisResult, or null */ },
  "architecture_analysis": { /* ArchitectureAnalysisResult, or null */ },
  "summary":              { /* SystemAnalysisSummary */ },
  "issues":               [ /* SystemIssue array */ ],
  "recommendations":      [ /* SystemRecommendation array */ ],
  "warnings":             [ ],
  "errors":               [ ],
  "generated_at":          "0001-01-01T00:00:00Z",
  "duration":             0,
  "version":              "",
  "config":               null
}
```

### `summary` 对象（`SystemAnalysisSummary`）

| 字段                          | 类型      | 说明                |
| --------------------------- | ------- | ----------------- |
| `total_modules`             | integer | 分析的模块总数。          |
| `total_packages`            | integer | 包总数。              |
| `total_dependencies`        | integer | 依赖边总数。            |
| `project_root`              | string  | 项目根目录。            |
| `overall_quality_score`     | number  | 综合质量评分，`0`–`100`。 |
| `maintainability_score`     | number  | 平均可维护性指数。         |
| `architecture_score`        | number  | 架构合规评分。           |
| `modularity_score`          | number  | 系统模块化评分。          |
| `technical_debt_hours`      | number  | 估计的技术债务总时长（小时）。   |
| `average_coupling`          | number  | 平均模块耦合度。          |
| `average_instability`       | number  | 平均不稳定性（I）。        |
| `cyclic_dependencies`       | integer | 参与循环的模块数。         |
| `architecture_violations`   | integer | 架构规则违规数。          |
| `high_risk_modules`         | integer | 标记为高风险的模块数。       |
| `critical_issues`           | integer | 严重问题数。            |
| `refactoring_candidates`    | integer | 需要重构的模块数。         |
| `architecture_improvements` | integer | 建议的架构改进数。         |

### `dependency_analysis` 对象

| 字段                      | 类型              | 说明                                                         |
| ----------------------- | --------------- | ---------------------------------------------------------- |
| `total_modules`         | integer         | 依赖图中的模块总数。                                                 |
| `total_dependencies`    | integer         | 边总数。                                                       |
| `root_modules`          | array of string | 没有出向依赖的模块。                                                 |
| `leaf_modules`          | array of string | 没有入向依赖的模块。                                                 |
| `module_metrics`        | object          | 模块名到 `ModuleDependencyMetrics` 的映射。                        |
| `dependency_matrix`     | object          | 模块到模块到布尔值的映射。                                              |
| `circular_dependencies` | object          | 循环检测结果；包含 `Cycles`（数组）和 `TotalCycles`（整数）。                 |
| `coupling_analysis`     | object          | 每模块耦合指标：`Ca`、`Ce`、`Instability`、`Abstractness`、`Distance`。 |
| `longest_chains`        | array           | `DependencyPath` 对象数组。                                     |
| `max_depth`             | integer         | 最大依赖深度。                                                    |

### `ModuleDependencyMetrics` 对象

| 字段                        | 类型              | 说明                              |           |                    |
| ------------------------- | --------------- | ------------------------------- | --------- | ------------------ |
| `module_name`             | string          | 完全限定模块名。                        |           |                    |
| `package`                 | string          | 父包。                             |           |                    |
| `file_path`               | string          | 源文件路径。                          |           |                    |
| `is_package`              | boolean         | 如果是包（有 `__init__.py`）则为 `true`。 |           |                    |
| `lines_of_code`           | integer         | 代码总行数。                          |           |                    |
| `function_count`          | integer         | 函数数量。                           |           |                    |
| `class_count`             | integer         | 类数量。                            |           |                    |
| `abstract_class_count`    | integer         | 抽象类数量。                          |           |                    |
| `public_interface`        | array of string | `__all__` 中或顶级公共名称。             |           |                    |
| `afferent_coupling`       | integer         | Ca — 依赖此模块的模块数。                 |           |                    |
| `efferent_coupling`       | integer         | Ce — 此模块依赖的模块数。                 |           |                    |
| `instability`             | number          | `I = Ce / (Ca + Ce)`，`0`–`1`。   |           |                    |
| `abstractness`            | number          | A — 抽象类 / 总类数，`0`–`1`。          |           |                    |
| `distance`                | number          | `D =                            | A + I - 1 | `，`0`–`1`。与主序列的距离。 |
| `maintainability`         | number          | 可维护性指数，`0`–`100`。               |           |                    |
| `technical_debt`          | number          | 估计的技术债务（小时）。                    |           |                    |
| `risk_level`              | string          | 取值：`low`、`medium`、`high`。       |           |                    |
| `direct_dependencies`     | array of string | 直接依赖。                           |           |                    |
| `transitive_dependencies` | array of string | 所有传递依赖。                         |           |                    |
| `dependents`              | array of string | 依赖此模块的模块。                       |           |                    |

### `CircularDependencyAnalysis` 对象

| 字段                           | 类型              | 说明                         |
| ---------------------------- | --------------- | -------------------------- |
| `has_circular_dependencies`  | boolean         | 存在循环时为 `true`。             |
| `total_cycles`               | integer         | 循环数量。                      |
| `total_modules_in_cycles`    | integer         | 涉及循环的模块数。                  |
| `circular_dependencies`      | array           | `CircularDependency` 对象数组。 |
| `cycle_breaking_suggestions` | array of string | 打破循环的建议。                   |
| `core_infrastructure`        | array of string | 出现在多个循环中的模块。               |

`CircularDependency.Severity` 枚举值：`low`、`medium`、`high`、`critical`。

`CircularDependency.dependencies` 的每个条目是循环中两个模块之间的一条 import。其 `location`（`file_path`、`start_line`、`end_line`）指向 `from` 中导入 `to` 的 import 语句。`longest_chains` 的条目没有 `location`。

### `coupling_analysis` 对象

| 字段                        | 类型              | 说明                 |
| ------------------------- | --------------- | ------------------ |
| `average_coupling`        | number          | 跨模块的平均耦合度。         |
| `coupling_distribution`   | object          | 耦合值（整数键）到数量的映射。    |
| `highly_coupled_modules`  | array of string | 高耦合模块。             |
| `loosely_coupled_modules` | array of string | 低耦合模块。             |
| `average_instability`     | number          | 平均不稳定性。            |
| `stable_modules`          | array of string | 低不稳定性模块。           |
| `instable_modules`        | array of string | 高不稳定性模块。           |
| `main_sequence_deviation` | number          | 与主序列的平均距离，`0`–`1`。 |
| `zone_of_pain`            | array of string | 稳定 + 具体的模块。        |
| `zone_of_uselessness`     | array of string | 不稳定 + 抽象的模块。       |
| `main_sequence`           | array of string | 位置良好的模块。           |

### `architecture_analysis` 对象

| 字段                        | 类型              | 说明                                                                             |
| ------------------------- | --------------- | ------------------------------------------------------------------------------ |
| `compliance_score`        | number          | 合规评分，`0`–`1`。按 `max(0, 1 - WeightedViolations / TotalRules)` 计算；无规则评估时为 `1.0`。 |
| `total_violations`        | integer         | 原始违规计数（与 `Violations` 数组长度一致）。                                                 |
| `weighted_violations`     | integer         | 用作 `ComplianceScore` 分子的加权违规数：`error × 5 + warning × 1`。                       |
| `total_rules`             | integer         | 评估的规则调用总数（`ComplianceScore` 的分母）。                                              |
| `layer_analysis`          | object \| null  | 分层分析结果。                                                                        |
| `cohesion_analysis`       | object \| null  | 包内聚性分析。                                                                        |
| `responsibility_analysis` | object \| null  | 单一职责原则违规分析。                                                                    |
| `violations`              | array           | `ArchitectureViolation` 对象数组。                                                  |
| `severity_breakdown`      | object          | 严重性到数量的映射。                                                                     |
| `recommendations`         | array           | `ArchitectureRecommendation` 对象数组。                                             |
| `refactoring_targets`     | array of string | 需要重构的模块。                                                                       |

`ArchitectureViolation.Type` 枚举值：`layer`、`cycle`、`coupling`、`responsibility`、`cohesion`。

`ArchitectureViolation.Severity` 枚举值：`info`、`warning`、`error`、`critical`。

对于 `layer` 违规，`ArchitectureViolation.location` 指向 `module` 中导入 `target` 的 import 语句。

## `suggestions` 数组

`Suggestion` 对象数组。使用 snake_case 字段名。

| 字段          | 类型    | 必需 | 说明                                      |
| ------------- | ------- | ---- | ----------------------------------------- |
| `category`    | string  | 是   | 见下方枚举。                              |
| `severity`    | string  | 是   | 取值：`critical`、`warning`、`info`。     |
| `effort`      | string  | 是   | 取值：`easy`、`moderate`、`hard`。        |
| `title`       | string  | 是   | 简短的人类可读标题。                      |
| `description` | string  | 是   | 完整描述。                                |
| `steps`       | array of string | 否 | 可操作的步骤。为空时省略。           |
| `file_path`   | string  | 否   | 源文件引用。                              |
| `function`    | string  | 否   | 函数名引用。                              |
| `class_name`  | string  | 否   | 类名引用。                                |
| `start_line`  | integer | 否   | 从 1 开始的行引用。为 `0` 时省略。        |
| `metric_value`| string  | 否   | 观测到的指标值（字符串形式）。            |
| `threshold`   | string  | 否   | 阈值（字符串形式）。                      |

`category` 枚举值：`complexity`、`dead_code`、`clone`、`coupling`、`cohesion`、`dependency`、`architecture`。

建议按优先级排序（严重性 x 工作量）。详见 `domain/suggestion.go` 中的确切排序函数。

## CSV 模式

CSV 输出通过 Go `encoding/csv` 包使用 RFC 4180 引用格式。

### `pyscn analyze --csv`

仅输出摘要。两列。纯 UTF-8 字符串，无类型注解。

| 列       | 类型   | 说明             |
| -------- | ------ | ---------------- |
| `Metric` | string | 指标名称。       |
| `Value`  | string | 指标值（字符串）。|

行（固定顺序）：

```csv
Metric,Value
Health Score,<integer>
Grade,<A|B|C|D|F|N/A>
Total Files,<integer>
Analyzed Files,<integer>
Average Complexity,<float with 2 decimals>
High Complexity Count,<integer>
Dead Code Count,<integer>
Critical Dead Code,<integer>
Unique Fragments,<integer>
Clone Groups,<integer>
Code Duplication,<float with 2 decimals>
Total Classes Analyzed,<integer>
High Coupling (CBO) Classes,<integer>
Average CBO,<float with 2 decimals>
```

pyscn 目前不通过 CLI 公开每个分析器的 CSV 模式 — `--csv` 仅生成上述摘要。如需每个发现的详细信息，请使用 `--json` 或 `--yaml`。

## 时间戳和版本信息

| 字段           | 格式                    | 说明                                                    |
| -------------- | ----------------------- | ------------------------------------------------------- |
| `generated_at` | RFC 3339 (ISO 8601)     | `time.Time` 序列化；可能包含亚秒精度和时区偏移。       |
| `duration_ms`  | integer（毫秒）         | 实际分析耗时。                                          |
| `version`      | string（语义版本号）    | pyscn 发布版本，例如 `"0.14.0"`。                       |

## 调用各格式

`pyscn analyze` 接受 `--json`、`--yaml`、`--csv`、`--html`（默认）之一。没有 `--format` 标志，也没有独立的 `complexity` / `deadcode` / `clone` / `deps` 子命令。通过 `--select` 运行单个分析器。

```bash
pyscn analyze --json src/
pyscn analyze --yaml src/
pyscn analyze --csv  src/
pyscn analyze --html src/    # default
pyscn analyze --json --select complexity src/
pyscn analyze --csv  --select deadcode   src/
pyscn analyze --yaml --select clones     src/
```

输出文件保存在 `.pyscn/reports/` 中；路径和文件名详情见[输出格式](index.md)。

## 相关文档

- [HTML 报告](html-report.md) — HTML 输出规范。
- [健康评分](health-score.md) — `summary.health_score` 和分类评分的推导。
