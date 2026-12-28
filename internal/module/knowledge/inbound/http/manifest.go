package knowledgehttp

import (
	"slices"

	"go_wp/pkg/modulekit"
)

// Manifest 是模块的自包含声明（T38）：拥有的表与词条分片文件名。
// 共享表（page_routes / setting_audit_logs 等）不在此声明。
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{
		Name: "knowledge",
		Tables: []string{
			"kb_account_chunks",
			"kb_account_documents",
			"kb_chunk_embeddings",
			"kb_chunks",
			"kb_document_versions",
			"kb_documents",
			"kb_embedding_spaces",
		},
		I18nShards: []string{"knowledge"},
	}
}

// PersonalManifest 剔除依赖工程或站点的表，公共定义由完整清单维护。
func PersonalManifest() modulekit.Manifest {
	m := Manifest()
	m.Tables = slices.DeleteFunc(m.Tables, func(table string) bool {
		switch table {
		case "kb_chunk_embeddings", "kb_chunks", "kb_document_versions", "kb_documents", "kb_embedding_spaces":
			return true
		}
		return false
	})
	return m
}

// ModuleManifest 让模块满足 modulekit.Provider；组合根按显式清单消费。
func (m *KnowledgeModule) ModuleManifest() modulekit.Manifest { return Manifest() }
