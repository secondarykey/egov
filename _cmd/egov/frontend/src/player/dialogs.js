// OS のファイルダイアログ（@wailsio/runtime の Dialogs）を包む。ダイアログはここを通して開く。
import { Dialogs } from '@wailsio/runtime'

// 親のウィンドウはフロントから呼べば自動で付き、出ている間は元の画面を操作できない。
// ただし押してから出るまでの連打は止まらないので、開いている間の 2 回目は開かずに '' を返す。
let opening = false

async function pathOf(open) {
  if (opening) return ''
  opening = true
  try {
    return (await open()) || ''
  } catch (err) {
    // Windows だけ、取り消すと reject される。取り消しは '' に揃える
    if (String(err?.message ?? err).includes('cancelled by user')) return ''
    throw err
  } finally {
    opening = false
  }
}

// ファイルを 1 つ選ぶ。取り消しは ''。
export const openFile = (options) => pathOf(() => Dialogs.OpenFile(options))

// 保存先を選ぶ。取り消しは ''。
export const saveFile = (options) => pathOf(() => Dialogs.SaveFile(options))
