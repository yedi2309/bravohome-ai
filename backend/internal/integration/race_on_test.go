//go:build race

package integration

// faultStride: con -race cada operación es varias veces más lenta, así que
// la inyección de fallos prueba 1 de cada 8 operaciones (faults_test.go). El
// barrido completo se ejecuta sin -race (task go:test, task go:cover:core).
const faultStride = 8
