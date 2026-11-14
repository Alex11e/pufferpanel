import { AnsiUp } from 'ansi_up'

const decoder = new TextDecoder('utf-8')

const ansiup = new AnsiUp()
ansiup.ansi_to_html('\u001b[m')

function handleCarriageReturn(line) {
  if (line.indexOf('\r') !== -1) {
    const parts = line.split('\r')
    let result = parts.shift()
    parts.map(part => {
      result = part + result.substring(part.length)
    })
    return result
  }

  return line
}

function markDaemon(line, panelName) {
  if (line.trim().indexOf('[DAEMON]') === 0) {
    const safeName = String(panelName).replace(/[&<>"']/g, char => ({
      '&': '&amp;',
      '<': '&lt;',
      '>': '&gt;',
      '"': '&quot;',
      "'": '&#39;'
    })[char])
    return `<span class="daemon-marker" data-name="${safeName}"></span>` + line.substring(8)
  }

  return line
}

function handleLine(line, panelName) {
  return markDaemon(handleCarriageReturn(line), panelName)
}

function decode(b64) {
  const bin = atob(b64)
  const bytes = new Uint8Array(bin.length)
  for (let i = 0; i < bytes.length; i++) {
    bytes[i] = bin.charCodeAt(i)
  }
  return decoder.decode(bytes, { stream: true })
}

let lastIncompleteLine = null

onmessage = function (e) {
  if (e.data.logs.length === 0) return
  const decoded = decode(Array.isArray(e.data.logs) ? e.data.logs.join('') : e.data.logs)
  if (!decoded) return
  let newLines = decoded.replaceAll('\r\n', '\n')
  const endOnNewline = newLines.endsWith('\n')
  newLines = newLines.split('\n')
  if (endOnNewline) newLines.pop()

  const updates = []

  newLines.map((line, i) => {
    line = ansiup.ansi_to_html(line)
    if (lastIncompleteLine) line = lastIncompleteLine.line + line

    if (lastIncompleteLine) {
      updates.push({ op: 'update', content: handleLine(line, e.data.panelName) })
      if ((newLines.length - 1) === i && !endOnNewline) {
        // this is the last line and it's not complete
        lastIncompleteLine = { line }
      } else {
        // not the last line, must be complete
        lastIncompleteLine = null
      }
    } else {
      updates.push({ op: 'append', content: handleLine(line, e.data.panelName) })
      if ((newLines.length - 1) === i && !endOnNewline) {
        // this is the last line and it's not complete
        lastIncompleteLine = { line }
      }
    }
  })

  postMessage(updates)
}
