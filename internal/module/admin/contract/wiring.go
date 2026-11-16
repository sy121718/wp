package admincontract

import "go_wp/pkg/wiring"

// 本模块提供给装配期其他模块的能力键。
const CapAdminService wiring.Key = "admin.AdminService"
const CapRoleService wiring.Key = "admin.RoleService"
const CapPermService wiring.Key = "admin.PermService"
const CapMenuService wiring.Key = "admin.MenuService"
const CapDeptService wiring.Key = "admin.DeptService"
const CapAuthzContextService wiring.Key = "admin.AuthzContextService"
const CapRuleService wiring.Key = "admin.RuleService"
