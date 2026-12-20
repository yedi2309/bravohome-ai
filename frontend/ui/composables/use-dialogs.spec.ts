import { beforeEach, describe, expect, it } from 'vitest'
import { closeDialog, DIALOG_IDS, isDialogOpen, matchesHotkey, openDialog, resetDialogs, useDialog } from './use-dialogs'

beforeEach(() => resetDialogs())

const key = (k: Partial<KeyboardEvent>) => ({
  key: '', code: '', ctrlKey: false, metaKey: false, shiftKey: false, altKey: false, target: null, ...k,
}) as KeyboardEvent

describe('DialogProvider', () => {
  it('declares 32 unique dialog ids', () => {
    expect(DIALOG_IDS).toHaveLength(32)
    expect(new Set(DIALOG_IDS).size).toBe(32)
  })

  it('resolves with the result when the dialog closes', async () => {
    const d = useDialog('confirm')
    const p = openDialog('confirm', { title: 'Delete?', message: 'Sure?' })
    expect(d.open.value).toBe(true)
    expect(d.params.value.title).toBe('Delete?')
    d.close(true)
    await expect(p).resolves.toBe(true)
    expect(isDialogOpen('confirm')).toBe(false)
  })

  it('resolves undefined on cancel and when reopened', async () => {
    const first = openDialog('create-tag')
    const second = openDialog('create-tag', { name: 'x' })
    await expect(first).resolves.toBeUndefined()
    useDialog('create-tag').open.value = false
    await expect(second).resolves.toBeUndefined()
  })

  it('stacks independent dialogs', () => {
    void openDialog('create-item')
    void openDialog('scanner')
    closeDialog('scanner', { text: 'x' })
    expect(isDialogOpen('create-item')).toBe(true)
  })
})

describe('hotkeys', () => {
  it('matches Ctrl+` and Shift+digit by physical key', () => {
    expect(matchesHotkey(key({ key: '`', code: 'Backquote', ctrlKey: true }), { key: '`', ctrl: true })).toBe(true)
    expect(matchesHotkey(key({ key: 'º', code: 'Backquote', ctrlKey: true }), { key: '`', ctrl: true })).toBe(true)
    expect(matchesHotkey(key({ key: '!', code: 'Digit1', shiftKey: true }), { key: '1', shift: true })).toBe(true)
    expect(matchesHotkey(key({ key: '1', code: 'Digit1' }), { key: '1', shift: true })).toBe(false)
  })

  it('ignores plain shortcuts while typing in a field', () => {
    const input = { isContentEditable: false, closest: () => ({}) } as unknown as EventTarget
    expect(matchesHotkey(key({ key: '!', code: 'Digit1', shiftKey: true, target: input }), { key: '1', shift: true })).toBe(false)
    expect(matchesHotkey(key({ key: '`', code: 'Backquote', ctrlKey: true, target: input }), { key: '`', ctrl: true })).toBe(true)
  })
})
