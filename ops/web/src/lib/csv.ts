/** Saves rows as a file a spreadsheet opens. */
export function saveCsv(name: string, head: string[], rows: (string | number | undefined)[][]) {
  // A leading = + - @ would run as a formula in Excel, so it gets a quote mark.
  const cell = (v: string | number | undefined) => {
    const s = String(v ?? '')
    return `"${(/^[=+\-@]/.test(s) && typeof v !== 'number' ? `'${s}` : s).replace(/"/g, '""')}"`
  }
  const text = [head, ...rows].map((r) => r.map(cell).join(',')).join('\r\n')
  const url = URL.createObjectURL(new Blob(['\ufeff', text], { type: 'text/csv' }))
  const a = Object.assign(document.createElement('a'), { href: url, download: `${name}.csv` })
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
