package support

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"

	"gorm.io/gorm"

	"go_wp/pkg/test/testenv"
	"go_wp/public/schema"
)

func NewMigratedPGTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := newTestDatabase(t, localPGEndpoint(), true, false)
	if err != nil {
		if !errors.Is(err, testenv.ErrPGUnavailable) {
			t.Fatalf("构造迁移测试库失败：%v", err)
		}
		FailIfRequiredPG(t, err)
		t.Skipf("本地 PostgreSQL 不可用，跳过测试：%v", err)
		return nil
	}
	return db
}

func NewMigratedPGTestDBTranslateError(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := newTestDatabase(t, localPGEndpoint(), true, true)
	if err != nil {
		if !errors.Is(err, testenv.ErrPGUnavailable) {
			t.Fatalf("构造迁移测试库失败：%v", err)
		}
		FailIfRequiredPG(t, err)
		t.Skipf("本地 PostgreSQL 不可用，跳过测试：%v", err)
		return nil
	}
	return db
}

// ApplySchema 载入 schema 并把模板库重置成「一个工程都没有」。
//
// schema.Apply 每次都会跑 defaults.sql，而它在「没有工程」时会补一条默认站点（单体开箱即用）。
// 夹具普遍按「工程唯一」组织并自己建工程，所以这里统一在 Apply 之后清掉那条默认站点；
// 需要默认站点本身的用例请直接调 schema.Apply。
func ApplySchema(t *testing.T, db *gorm.DB) {
	t.Helper()
	if db == nil {
		return
	}
	if err := schema.Apply(db); err != nil {
		t.Fatalf("载入 schema 失败: %v", err)
	}
	StripSeededDefaultProject(t, db)
}

// StripSeededDefaultProject 删掉 defaults.sql 播种的「默认站点」。
//
// defaults.sql 每次 Apply 都会在「一个工程都没有」时补一条默认站点（生产要的单体开箱即用），
// 而 feature 夹具普遍把「工程唯一」当作隐含前提、随后自己建工程：两条叠在一起就变成两个工程，
// 任何没显式传 projectID 的查询都会退化成 ErrProjRequired。需要单工程前提的夹具先调这个。
func StripSeededDefaultProject(t *testing.T, db *gorm.DB) {
	t.Helper()
	if db == nil {
		return
	}
	if err := stripSeededDefaultProject(db); err != nil {
		t.Fatalf("清理默认站点工程失败：%v", err)
	}
}

// seededProjectID 是 defaults.sql 播种的「默认站点」工程 id。
const seededProjectID = "00000000-0000-0000-0000-000000000001"

// seedRootTable 是那次播种的根表：工程级数据都直接或间接挂在它的这一行上。
const seedRootTable = "projects"

// deletedKeysTable 暂存「要删的键值」，只在同一条连接的事务里有效。
const deletedKeysTable = "tmp_seeded_project_deleted"

// fkEdge 是 information_schema 里的一条**单列**外键：child.childColumn → parent.parentColumn。
//
// 只收单列外键：复合外键在 information_schema 的 key_column_usage / constraint_column_usage
// 里会被拼成多行笛卡尔积（分区表的 (product_id, stock_id) 会凑出 4 条假边），
// 拿它做删除会删错行。
type fkEdge struct {
	ChildTable   string
	ChildColumn  string
	ParentTable  string
	ParentColumn string
}

// singleColumnForeignKeys 现查当前 schema 的单列外键图。
func singleColumnForeignKeys(db *gorm.DB) ([]fkEdge, error) {
	const query = `
WITH fk AS (
    SELECT tc.constraint_schema AS cs, tc.constraint_name AS cn, tc.table_name AS ct,
           (SELECT count(*) FROM information_schema.key_column_usage k
             WHERE k.constraint_schema = tc.constraint_schema
               AND k.constraint_name = tc.constraint_name) AS child_cols,
           (SELECT count(*) FROM information_schema.constraint_column_usage c
             WHERE c.constraint_schema = tc.constraint_schema
               AND c.constraint_name = tc.constraint_name) AS parent_cols
    FROM information_schema.table_constraints tc
    WHERE tc.constraint_type = 'FOREIGN KEY'
      AND tc.table_schema = current_schema()
)
SELECT fk.ct AS child_table, kcu.column_name AS child_column,
       ccu.table_name AS parent_table, ccu.column_name AS parent_column
FROM fk
JOIN information_schema.key_column_usage kcu
  ON kcu.constraint_schema = fk.cs AND kcu.constraint_name = fk.cn
JOIN information_schema.constraint_column_usage ccu
  ON ccu.constraint_schema = fk.cs AND ccu.constraint_name = fk.cn
WHERE fk.child_cols = 1 AND fk.parent_cols = 1
ORDER BY child_table, child_column, parent_table, parent_column`
	var edges []fkEdge
	if err := db.Raw(query).Scan(&edges).Error; err != nil {
		return nil, err
	}
	return edges, nil
}

// stripSeededDefaultProject 按外键依赖把默认站点工程连根删干净。
//
// 依赖表是**从系统目录现查**的，不写死表名：defaults.sql 播什么（内容模板、版本、组件钉、
// 演示门面…）由 schema 演进决定，写死清单会在下一次新增外键时静默失效（表现为模板库建不起来）。
//
// 顺序必须由 FK 图算出来，不能拿 information_schema 的返回顺序凑：
//   - information_schema 的行序没有任何保证，既不是建表顺序，也不保证两次查询一致；
//   - 旧实现照返回序删，删到 content_templates 时子表 content_template_versions 可能还没删，
//     直接撞 content_template_versions_template_id_fkey（SQLSTATE 23503），模板库因此建不起来；
//   - 「删两轮」也不够：轮内顺序同样不定，孙表（模板版本 → 组件钉、快照 → 模板版本）
//     能不能活下来全靠运气。
//
// 现在分三步，全部由这张图决定：
//  1. 现查单列外键边（复合外键丢掉，见 fkEdge 的注释）；
//  2. Kahn 拓扑排序得出「子表先删、父表后删」的表顺序，根表 projects 固定压到最后；
//  3. 先在临时表里**收敛出要删的键值集合**：从默认站点这一行出发，沿 FK 边一层层把
//     引用它的子行键值补进来，直到某一轮不再新增；再按第 2 步的顺序逐表删除。
//
// 「先收敛、后删除」是关键：收敛时父表都还在，孙表能经父行查到键值；删除时子表已经全清，
// 父表不会撞外键。任何 schema 演进（新增工程级表、新增外键、加成链）都自动覆盖。
func stripSeededDefaultProject(db *gorm.DB) error {
	// 临时表只对一条连接可见，所以整个流程跑在 Connection 给的固定连接上。
	return db.Connection(func(conn *gorm.DB) error {
		edges, err := singleColumnForeignKeys(conn)
		if err != nil {
			return fmt.Errorf("读取外键图失败: %w", err)
		}
		order := deleteOrder(edges)
		return conn.Transaction(func(tx *gorm.DB) error {
			if err := prepareDeletedKeys(tx); err != nil {
				return err
			}
			if err := collectDeletedKeys(tx, edges); err != nil {
				return err
			}
			return deleteCollectedRows(tx, edges, order)
		})
	})
}

// deleteOrder 用 Kahn 拓扑排序给出「子表先删、父表后删」的表顺序。
//
// 图的边是 child → parent（子表引用父表），所以入度为 0 的表是没人引用的叶子表，要先删；
// 入度在子表出队后递减，父表随之就绪。同一层的就绪集合按表名排序，保证每次调用顺序一致
// （顺序稳定才谈得上可复现的失败）。自引用不参与排序：同一张表的删除是**一条**语句，
// 语句内的引用（树形 parent_id）在语句结束时才校验，天然安全。
//
// 环与自引用链不会卡死出队：卡住的表按表名补在末尾（本仓现网 FK 图无跨表环）。
func deleteOrder(edges []fkEdge) []string {
	children := make(map[string][]string, len(edges)) // parent → 引用它的子表
	indegree := make(map[string]int, len(edges))
	nodes := make(map[string]bool, len(edges))
	seenPair := make(map[[2]string]bool, len(edges))
	for _, e := range edges {
		nodes[e.ChildTable] = true
		nodes[e.ParentTable] = true
		if e.ChildTable == e.ParentTable {
			continue
		}
		// 同一对 (child, parent) 可能在多列上有外键，入度只记一次。
		pair := [2]string{e.ChildTable, e.ParentTable}
		if seenPair[pair] {
			continue
		}
		seenPair[pair] = true
		indegree[e.ParentTable]++
		children[e.ChildTable] = append(children[e.ChildTable], e.ParentTable)
	}

	ready := make([]string, 0, len(nodes))
	for table := range nodes {
		if indegree[table] == 0 {
			ready = append(ready, table)
		}
	}
	sort.Strings(ready)

	order := make([]string, 0, len(nodes))
	for len(ready) > 0 {
		table := ready[0]
		ready = ready[1:]
		order = append(order, table)
		for _, parent := range children[table] {
			indegree[parent]--
			if indegree[parent] != 0 {
				continue
			}
			ready = append(ready, parent)
			sort.Strings(ready)
		}
	}

	if len(order) < len(nodes) {
		done := make(map[string]bool, len(order))
		for _, table := range order {
			done[table] = true
		}
		rest := make([]string, 0, len(nodes)-len(order))
		for table := range nodes {
			if !done[table] {
				rest = append(rest, table)
			}
		}
		sort.Strings(rest)
		order = append(order, rest...)
	}

	// 根表必须最后删：它是所有工程级数据的父表。
	out := make([]string, 0, len(order)+1)
	for _, table := range order {
		if table != seedRootTable {
			out = append(out, table)
		}
	}
	return append(out, seedRootTable)
}

// prepareDeletedKeys 建/清「要删的键值」暂存表。
//
// 连接可能复用（连接池里残留上一次的临时表），所以先 IF NOT EXISTS 再 TRUNCATE。
func prepareDeletedKeys(tx *gorm.DB) error {
	stmt := fmt.Sprintf(`CREATE TEMP TABLE IF NOT EXISTS %s (
		tbl text NOT NULL,
		col text NOT NULL,
		val text NOT NULL,
		PRIMARY KEY (tbl, col, val)
	)`, deletedKeysTable)
	if err := tx.Exec(stmt).Error; err != nil {
		return fmt.Errorf("创建删除键值暂存表失败: %w", err)
	}
	if err := tx.Exec("TRUNCATE " + deletedKeysTable).Error; err != nil {
		return fmt.Errorf("清空删除键值暂存表失败: %w", err)
	}
	return nil
}

// collectDeletedKeys 收敛出「默认站点这一行连带的全部键值」。
//
// 集合里的每个元素是 (表, 列, 值)：某张表里「必须删掉的那一行」在某一列上的取值。
// 记多列而不是只记一个主键，是因为父行可能是从 `project_id` 这种列被发现的，
// 而子行要靠父行的**被引用列**（通常是 id）才能匹配上 —— 两者的值相等，但列名不同。
//
// 种子是根行在各被引用列上的取值（默认站点由 defaults.sql 用固定 uuid 建）；
// 然后反复扫所有 FK 边，把「父表被引用列的值已在集合里」的子行补进来，直到某一轮不再新增。
func collectDeletedKeys(tx *gorm.DB, edges []fkEdge) error {
	// keyColumns[T] = T 上被外键引用到的列，也就是 T 的行身份。
	keyColumns := make(map[string][]string, len(edges))
	for _, e := range edges {
		keyColumns[e.ParentTable] = appendUniqueString(keyColumns[e.ParentTable], e.ParentColumn)
	}

	rootColumns := keyColumns[seedRootTable]
	if len(rootColumns) == 0 {
		// 没有任何外键指向根表：只剩根行自己。
		rootColumns = []string{"id"}
	}
	for _, column := range rootColumns {
		stmt := fmt.Sprintf(`INSERT INTO %s (tbl, col, val)
			SELECT ?, ?, p.%s::text
			FROM %s p
			WHERE p.id::text = ? AND p.%s IS NOT NULL
			ON CONFLICT DO NOTHING`,
			deletedKeysTable, quoteIdent(column), quoteIdent(seedRootTable), quoteIdent(column))
		if err := tx.Exec(stmt, seedRootTable, column, seededProjectID).Error; err != nil {
			return fmt.Errorf("登记默认站点工程行失败: %w", err)
		}
	}

	// 收敛轮次上限取边数 + 2：最短链至少推进一层，正常情况下 2~3 轮就归零。
	maxPass := len(edges) + 2
	for pass := 0; pass < maxPass; pass++ {
		var added int64
		for _, e := range edges {
			// 子行按「行身份列 + 发现它的那一列」一起登记：
			//   身份列（如 content_templates.id）给孙表继续往下追；
			//   发现列（如 content_templates.project_id）保证即使身份列为空也能删到这一行。
			for _, keyColumn := range appendUniqueString(keyColumns[e.ChildTable], e.ChildColumn) {
				stmt := fmt.Sprintf(`INSERT INTO %s (tbl, col, val)
					SELECT DISTINCT ?, ?, c.%s::text
					FROM %s c
					JOIN %s d
					  ON d.tbl = ? AND d.col = ? AND d.val = c.%s::text
					WHERE c.%s IS NOT NULL
					ON CONFLICT DO NOTHING`,
					deletedKeysTable,
					quoteIdent(keyColumn), quoteIdent(e.ChildTable),
					deletedKeysTable,
					quoteIdent(e.ChildColumn), quoteIdent(keyColumn))
				res := tx.Exec(stmt, e.ChildTable, keyColumn, e.ParentTable, e.ParentColumn)
				if res.Error != nil {
					return fmt.Errorf("登记 %s.%s 的待删行失败: %w", e.ChildTable, keyColumn, res.Error)
				}
				added += res.RowsAffected
			}
		}
		if added == 0 {
			return nil
		}
	}
	return nil
}

// deleteCollectedRows 按拓扑序逐表删除已登记的键值行。
//
// 每张表只发**一条** DELETE（多列用 OR 串起来）：同表内的树形引用（parent_id）只有在
// 一条语句里同时删掉父子才不会撞外键；分成多条就会踩到还没删的那半棵子树。
// 每条分支都带上 `d.col = <列名>`，避免不同列的键值互相串门（模板 id 与工程 id 同为 uuid）。
func deleteCollectedRows(tx *gorm.DB, edges []fkEdge, order []string) error {
	columns := make(map[string][]string, len(order))
	for _, e := range edges {
		columns[e.ChildTable] = appendUniqueString(columns[e.ChildTable], e.ChildColumn)
		columns[e.ParentTable] = appendUniqueString(columns[e.ParentTable], e.ParentColumn)
	}
	columns[seedRootTable] = appendUniqueString(columns[seedRootTable], "id")

	for _, table := range order {
		cols := columns[table]
		if len(cols) == 0 {
			continue
		}
		predicates := make([]string, 0, len(cols))
		args := make([]any, 0, len(cols)+1)
		args = append(args, table)
		for _, column := range cols {
			predicates = append(predicates, fmt.Sprintf("(d.col = ? AND t.%s::text = d.val)", quoteIdent(column)))
			args = append(args, column)
		}
		stmt := fmt.Sprintf(`DELETE FROM %s t USING %s d
			WHERE d.tbl = ? AND (%s)`,
			quoteIdent(table), deletedKeysTable, strings.Join(predicates, " OR "))
		if err := tx.Exec(stmt, args...).Error; err != nil {
			return fmt.Errorf("删除 %s 上的默认站点数据失败: %w", table, err)
		}
	}
	// 根行兜底：拓扑序已把它压到最后，这里再按 id 删一次（幂等）。
	if err := tx.Exec(
		fmt.Sprintf("DELETE FROM %s WHERE id::text = ?", quoteIdent(seedRootTable)),
		seededProjectID,
	).Error; err != nil {
		return fmt.Errorf("删除默认站点工程行失败: %w", err)
	}
	return nil
}

// referencedColumnsOf 列出被外键指向的 (table, column) 里的列，按列名排序。
func referencedColumnsOf(edges []fkEdge, table string) []string {
	var out []string
	for _, e := range edges {
		if e.ParentTable == table {
			out = appendUniqueString(out, e.ParentColumn)
		}
	}
	sort.Strings(out)
	return out
}

func appendUniqueString(list []string, value string) []string {
	for _, item := range list {
		if item == value {
			return list
		}
	}
	return append(list, value)
}

// quoteIdent 给来自 information_schema 的标识符加引号（列名可能是保留字）。
func quoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// BoolPtr 给需要区分「没传」与「显式 false」的请求字段取地址。
func BoolPtr(v bool) *bool { return &v }

func SeedProjectRow(t *testing.T, db *gorm.DB, id, name string) {
	t.Helper()
	if name == "" {
		name = "测试站点"
	}
	if err := db.Exec(
		"INSERT INTO projects (id, name, settings, create_time, update_time) VALUES (?, ?, '{}'::jsonb, NOW(), NOW())",
		id, name,
	).Error; err != nil {
		t.Fatalf("准备工程行失败：%v", err)
	}
}

// SeedDefaultSiteRow 在已有工程下创建默认草稿站点，供页面和实例共用。
func SeedDefaultSiteRow(t *testing.T, db *gorm.DB, projectID string) string {
	t.Helper()
	var siteID string
	if err := db.Raw(`INSERT INTO sites (project_id,code,name,is_default) VALUES (?, 'main','测试站点',true) RETURNING id`, projectID).Scan(&siteID).Error; err != nil {
		t.Fatalf("准备站点行失败：%v", err)
	}
	return siteID
}
