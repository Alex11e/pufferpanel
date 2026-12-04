export class ServerApi {
  _api = null

  constructor(api) {
    this._api = api
  }

  async create(data) {
    const c = (crypto || {}).getRandomValues ? crypto : ((crypto || {}).webcrypto || {}).getRandomValues ? crypto.webcrypto.getRandomValues : undefined
    if (c === undefined) throw new Error('no suitable crypto found')
    const id = Array.from(c.getRandomValues(new Uint8Array(4))).map(b => b.toString(16).padStart(2, '0')).join('')
    await this._api.put(`/api/servers/${id}`, data)
    return id
  }

  async list(page = 1, pageSize, name, type) {
    const query = { page }
    if (pageSize) query.limit = pageSize
    if (name) query.name = `*${name}*`
    if (type) query.type = type
    const res = await this._api.get('/api/servers', query)
    return res.data
  }

  async get(id, withSocket = true) {
    const res = await this._api.get(`/api/servers/${id}?perms`)
    if (withSocket) {
      return new Server(this._api, res.data)
    } else {
      return res.data
    }
  }

  async getStatus(id) {
    const res = await this._api.get(`/api/servers/${id}/status`)
    if (res.data.installing) return 'installing'
    if (res.data.running) return 'online'
    return 'offline'
  }

  async allocations(id) {
    const res = await this._api.get(`/api/servers/${id}/allocations`)
    return res.data
  }

  async allocatePort(id, request = {}) {
    const res = await this._api.post(`/api/servers/${id}/allocations`, request)
    return res.data
  }

  async updatePrimaryPort(id, port) {
    const res = await this._api.put(`/api/servers/${id}/allocations/primary`, { port: Number(port) })
    return res.data
  }

  async releasePort(id, allocationId) {
    await this._api.delete(`/api/servers/${id}/allocations/${allocationId}`)
    return true
  }

  async getStats(id, options = {}) {
    const res = await this._api.get(`/api/servers/${id}/stats`, undefined, undefined, options)
    return res?.data
  }

  async getQuery(id, options = {}) {
    const res = await this._api.get(`/api/servers/${id}/query`, undefined, undefined, options)
    return res?.data
  }

  async canQuery(id, options = {}) {
    const res = await this._api.head(`/api/servers/${id}/query`, undefined, undefined, options)
    if (!res || res.unavailable) return null
    return res.status === 202
  }

  async action(id, action, wait = false) {
    const url = `/api/servers/${id}/${action}${wait ? '?wait=true' : ''}`
    await this._api.post(url)
    return true
  }

  async start(id, wait = false) {
    return await this.action(id, 'start', wait)
  }

  async restart(id, wait = false) {
    return await this.action(id, 'restart', wait)
  }

  async stop(id, wait = false) {
    return await this.action(id, 'stop', wait)
  }

  async kill(id, wait = false) {
    return await this.action(id, 'kill', wait)
  }

  async install(id, wait = false) {
    return await this.action(id, 'install', wait)
  }

  async resizeVpsDisk(id, sizeGiB) {
    const res = await this._api.post(`/api/servers/${id}/vps/disk`, { sizeGiB })
    return res.data
  }

  async reload(id) {
    await this._api.post(`/api/servers/${id}/reload`)
    return true
  }

  async sendCommand(id, command) {
    await this._api.post(`/api/servers/${id}/console`, command)
    return true
  }

  async getConsole(id, time = 0) {
    const res = await this._api.get(`/api/servers/${id}/console?time=${time}`)
    return res.data
  }

  async updateName(id, name) {
    await this._api.put(`/api/servers/${id}/name/${encodeURIComponent(name)}`)
    return true
  }

  async getFlags(id) {
    const res = await this._api.get(`/api/servers/${id}/flags`)
    return res.data
  }

  async setFlags(id, flags) {
    await this._api.post(`/api/servers/${id}/flags`, flags)
    return true
  }

  async getDefinition(id) {
    const res = await this._api.get(`/api/servers/${id}/definition`)
    return res.data
  }

  async updateDefinition(id, data) {
    await this._api.put(`/api/servers/${id}/definition`, data)
    return true
  }

  async getData(id) {
    const res = await this._api.get(`/api/servers/${id}/data`)
    return res.data
  }

  async adminUpdateData(id, data) {
    await this._api.put(`/api/servers/${id}/data`, data)
    return true
  }

  async updateData(id, data) {
    await this._api.post(`/api/servers/${id}/data`, data)
    return true
  }

  async getUsers(id) {
    const res = await this._api.get(`/api/servers/${id}/user`)
    return res.data
  }

  async getUser(id, email) {
    const res = await this._api.get(`/api/servers/${id}/user/${email}`)
    return res.data
  }

  async updateUser(id, user) {
    await this._api.put(`/api/servers/${id}/user/${user.email}`, user)
    return true
  }

  async deleteUser(id, email) {
    await this._api.delete(`/api/servers/${id}/user/${email}`)
    return true
  }

  getFileUrl (id, path) {
    if (path.indexOf('/') === 0) path = path.substring(1)
    path = encodeURIComponent(path)
    path = path.replace(/%2F/g, '/')
    return `/api/servers/${id}/file/${path}`
  }

  async getFile(id, path = '', raw = false, allowMissing = false) {
    if (path.indexOf('/') === 0) path = path.substring(1)
    const options = raw ? { responseType: 'arraybuffer' } : {}
    // A 404 is returned instead of raising the global error dialog.
    if (allowMissing) options.unhandledErrors = [404]
    const res = await this._api.get(
      this.getFileUrl(id, path),
      undefined,
      undefined,
      options
    )
    if (!res) return null

    if (raw) {
      return new TextDecoder('utf-8').decode(new Uint8Array(res.data))
    } else {
      return res.data
    }
  }

  async fileExists(id, path) {
    if (path.indexOf('/') === 0) path = path.substring(1)
    try {
      const res = await this._api._axios.get(this._api._host + this.getFileUrl(id, path))

      if (res.headers['content-disposition']) {
        return 'file'
      } else {
        return 'folder'
      }
    } catch (e) {
      if (e.response?.status === 404) return false
      this._api._handleError(e)
    }
  }

  async uploadFile(id, path, content, onUploadProgress, createOnly = false) {
    if (path.indexOf('/') === 0) path = path.substring(1)
    let blob = null
    if (content instanceof Blob || content instanceof File) {
      blob = content
    } else if (typeof content === 'string') {
      blob = new Blob([content])
    } else {
      blob = new Blob([JSON.stringify(content)])
    }

    const data = new FormData()
    data.append('file', blob)

    const url = this.getFileUrl(id, path)
    const response = await this._api.put(
      createOnly ? url.replace(`/api/servers/${id}/file/`, `/api/servers/${id}/file-create/`) : url,
      data,
      undefined,
      { 'Content-Type': 'multipart/formdata' },
      {
        onUploadProgress,
        onError: createOnly ? error => [404, 409].includes(error.response?.status) ? error.response : false : undefined
      }
    )
    if (createOnly && response?.status === 409) {
      const error = new Error('File already exists')
      error.code = 'FILE_EXISTS'
      throw error
    }
    if (createOnly && response?.status === 404) {
      const error = new Error('Exclusive file creation is not supported by this node')
      error.code = 'CREATE_UNAVAILABLE'
      throw error
    }
    return true
  }

  async createFolder(id, path) {
    if (path.indexOf('/') === 0) path = path.substring(1)
    await this._api.put(
      this.getFileUrl(id, path),
      undefined,
      { folder: true }
    )
    return true
  }

  async archiveFile(id, destination, files) {
    if (destination.startsWith('/')) destination = destination.substring(1)
    if (!Array.isArray(files)) files = [files]
    files.map(file => file.startsWith('/') ? file.substring(1) : file)
    await this._api.post(`/api/servers/${id}/archive/${destination}`, files)
    return true
  }

  async extractFile(id, path, destination) {
    if (path.startsWith('/')) path = path.substring(1)
    await this._api.post(`/api/servers/${id}/extract/${path}`, undefined, { destination })
    return true
  }

  async getBackups(id) {
    const res = await this._api.get(`/api/servers/${id}/backup`)
    return res.data
  }

  async createBackup(id, name) {
    await this._api.post(`/api/servers/${id}/backup/create`, undefined, { name })
    return true
  }

  async updateMetadata(id, metadata) {
    await this._api.put(`/api/servers/${id}/metadata`, metadata)
    return true
  }

  async getActivity(id, options = {}) {
    const res = await this._api.get(`/api/servers/${id}/activity`, undefined, undefined, options)
    return res?.data
  }

  async getDatabase(id) {
    const res = await this._api.get(`/api/servers/${id}/database`)
    return res.data
  }

  async saveDatabase(id, database) {
    const res = await this._api.put(`/api/servers/${id}/database`, database)
    return res.data
  }

  async deleteDatabase(id) {
    await this._api.delete(`/api/servers/${id}/database`)
    return true
  }

  async getDatabase(id) {
    const res = await this._api.get(`/api/servers/${id}/database`)
    return res.data
  }

  async saveDatabase(id, database) {
    const res = await this._api.put(`/api/servers/${id}/database`, database)
    return res.data
  }

  async deleteDatabase(id) {
    await this._api.delete(`/api/servers/${id}/database`)
    return true
  }

  async getRecentActivity() {
    const res = await this._api.get('/api/activity')
    return res.data
  }

  async setAutomaticBackup(id, enabled, retention, intervalHours = 24) {
    await this._api.put(`/api/servers/${id}/backup/automatic`, { enabled, retention, intervalHours })
    return true
  }

  async deleteBackup(id, backupId) {
    await this._api.delete(`/api/servers/${id}/backup/${backupId}`)
    return true
  }

  async restoreBackup(id, backupId) {
    await this._api.post(`/api/servers/${id}/backup/restore/${backupId}`)
    return true
  }

  async getRestoreStatus(id) {
    const res = await this._api.get(`/api/servers/${id}/backup/restore-status`)
    return res.data
  }

  getBackupUrl (id,backupId) {
    return `/api/servers/${id}/backup/download/${backupId}`
  }

  async deleteFile(id, path) {
    if (path.indexOf('/') === 0) path = path.substring(1)
    await this._api.delete(this.getFileUrl(id, path))
    return true
  }

  async delete(id, skipNode = false) {
    await this._api.delete(`/api/servers/${id}${skipNode ? '?skipNode' : ''}`)
    return true
  }
}

class Server {
  _expectClose = false
  _connectionAttemptsFailed = 0
  _connectionAttemptsMax = 5
  _connectionFailReset = null
  _reconnectTimer = null
  _socket = null
  _api = null
  _tasks = []
  _emitter = null
  readyState = WebSocket.CONNECTING

  constructor(api, serverData) {
    // inlined https://github.com/ai/nanoevents because just depending on it breaks nodejs somehow...
    this._emitter = {
      events: {},
      emit(event, ...args) {
        let callbacks = this.events[event] || []
        for (let i = 0, length = callbacks.length; i < length; i++) {
          callbacks[i](...args)
        }
      },
      on(event, cb) {
        this.events[event]?.push(cb) || (this.events[event] = [cb])
        return () => {
          this.events[event] = this.events[event]?.filter(i => cb !== i)
        }
      }
    }

    this.id = serverData.server.id
    this.ip = serverData.server.ip
    this.name = serverData.server.name
    this.node = serverData.server.node
    this.port = serverData.server.port
    this.allocations = serverData.server.allocations || []
    this.subdomain = serverData.server.subdomain
    this.autoBackupEnabled = serverData.server.autoBackupEnabled
    this.autoBackupRetention = serverData.server.autoBackupRetention || 24
    this.autoBackupInterval = serverData.server.autoBackupInterval || 24
    this.notes = serverData.server.notes || ''
    this.tags = serverData.server.tags || ''
    this.expiresAt = serverData.server.expiresAt || null
    this.backupLimit = serverData.server.backupLimit || 0
    this.type = serverData.server.type
    this.icon = serverData.server.icon || ''
    this._scopes = serverData.permissions.scopes
    this._api = api
    this._openSocket()
    this.emit('open')
  }

  hasScope(scope) {
    if (this._scopes.indexOf(scope) !== -1) return true
    if (this._scopes.indexOf('server.admin') !== -1) return true
    return this._api.auth.hasScope('admin')
  }

  on(event, cb) {
    return this._emitter.on(event, cb)
  }

  emit(event, data) {
    return this._emitter.emit(event, data)
  }

  _openSocket() {
    if (this._expectClose) return
    let host = this._api._host
    if (!host && typeof window !== 'undefined') {
      host = window.location.origin
    }
    if (!host) throw new Error('cannot determine host to connect to')
    const secure = host.indexOf('https://') === 0 ||
      (!host.startsWith('http://') && typeof window !== 'undefined' && window.location.protocol === 'https:')
    const protocol = secure ? 'wss' : 'ws'
    if (host.indexOf('http://') === 0) host = host.substr(7)
    if (host.indexOf('https://') === 0) host = host.substr(8)
    host = host.replace(/\/$/, '')

    this._socket = new WebSocket(`${protocol}://${host}/api/servers/${this.id}/socket`)
    this.readyState = this._socket.readyState

    this._socket.addEventListener('open', e => this._onOpen(e))
    this._socket.addEventListener('message', e => this._onMessage(e))
    this._socket.addEventListener('close', e => this._onClose(e))
  }

  _onOpen(e) {
    this.readyState = this._socket.readyState
    this.emit('socket-open', e)
  }

  _onMessage(e) {
    this.readyState = this._socket.readyState
    const event = JSON.parse(e.data)

    this.emit('message', event)
    this.emit(event.type, event.data)
  }

  _onClose(e) {
    this.readyState = this._socket.readyState
    this.emit('socket-close', e)

    clearTimeout(this._connectionFailReset)
    if (this._expectClose) {
      this._cleanup()
    } else {
      // eslint-disable-next-line no-console
      console.warn('socket closed', e)
      if (this._connectionAttemptsFailed === this._connectionAttemptsMax) {
        // emit an error once after a certain number of failed retries
        // then keep retrying without emitting more errors until it works
        this._onError({ msg: 'Socket closed unexpectedly', event: e })
      }
      this._connectionAttemptsFailed += 1
      this._connectionFailReset = setTimeout(() => { this._connectionAttemptsFailed = 0 }, 30000)
      this._reconnectTimer = setTimeout(() => this._openSocket(), 5000)
    }
  }

  _onError(e) {
    // eslint-disable-next-line no-console
    console.error('SOCKET ERROR', e)

    this.readyState = this._socket.readyState
    this.emit('error', e)
  }

  _cleanup() {
    this._tasks.forEach(task => clearInterval(task))
    this._tasks = []
    clearTimeout(this._connectionFailReset)
    clearTimeout(this._reconnectTimer)
  }

  startTask(f, interval) {
    f()
    const task = setInterval(f, interval)
    this._tasks.push(task)
    return task
  }

  stopTask(ref) {
    clearInterval(ref)
    this._tasks = this._tasks.filter(task => task !== ref)
  }

  needsPolling() {
    const state = this._socket.readyState
    return state === WebSocket.CLOSING || state === WebSocket.CLOSED
  }

  async getStatus() {
    return await this._api.server.getStatus(this.id)
  }

  async getStats(options) {
    return await this._api.server.getStats(this.id, options)
  }

  async getActivity(options) {
    return await this._api.server.getActivity(this.id, options)
  }

  async getDatabase() {
    return await this._api.server.getDatabase(this.id)
  }

  async saveDatabase(database) {
    return await this._api.server.saveDatabase(this.id, database)
  }

  async deleteDatabase() {
    return await this._api.server.deleteDatabase(this.id)
  }

  async getDatabase() {
    return await this._api.server.getDatabase(this.id)
  }

  async saveDatabase(database) {
    return await this._api.server.saveDatabase(this.id, database)
  }

  async deleteDatabase() {
    return await this._api.server.deleteDatabase(this.id)
  }

  async setAutomaticBackup(enabled, retention, intervalHours = 24) {
    await this._api.server.setAutomaticBackup(this.id, enabled, retention, intervalHours)
    this.autoBackupEnabled = enabled
    this.autoBackupRetention = retention
    this.autoBackupInterval = intervalHours
  }

  async updateMetadata(metadata) {
    await this._api.server.updateMetadata(this.id, metadata)
    this.notes = metadata.notes
    this.tags = metadata.tags
    if (metadata.icon !== undefined) this.icon = metadata.icon
    this.emit('metadataUpdated', metadata)
  }

  async getQuery(options) {
    return await this._api.server.getQuery(this.id, options)
  }

  async canQuery(options) {
    return await this._api.server.canQuery(this.id, options)
  }

  async start() {
    return await this._api.server.start(this.id)
  }

  async restart() {
    return await this._api.server.restart(this.id)
  }

  async stop() {
    return await this._api.server.stop(this.id)
  }

  async kill() {
    return await this._api.server.kill(this.id)
  }

  async install() {
    return await this._api.server.install(this.id)
  }

  async resizeVpsDisk(sizeGiB) {
    return await this._api.server.resizeVpsDisk(this.id, sizeGiB)
  }

  async reload() {
    return await this._api.server.reload(this.id)
  }

  async sendCommand(command) {
    return await this._api.server.sendCommand(this.id, command)
  }

  async getConsole(since = 0) {
    return await this._api.server.getConsole(this.id, since)
  }

  async updateName(name) {
    const r = await this._api.server.updateName(this.id, name)
    this.name = name
    return r
  }

  async getFlags() {
    return await this._api.server.getFlags(this.id)
  }

  async setFlags(flags) {
    return await this._api.server.setFlags(this.id, flags)
  }

  async getDefinition() {
    return await this._api.server.getDefinition(this.id)
  }

  async updateDefinition(data) {
    return await this._api.server.updateDefinition(this.id, data)
  }

  async getData() {
    return await this._api.server.getData(this.id)
  }

  async adminUpdateData(data) {
    return await this._api.server.adminUpdateData(this.id, data)
  }

  async updateData(data) {
    return await this._api.server.updateData(this.id, data)
  }

  async delete(skipNode = false) {
    return await this._api.server.delete(this.id, skipNode)
  }

  async getUsers() {
    return await this._api.server.getUsers(this.id)
  }

  async updateUser(user) {
    return await this._api.server.updateUser(this.id, user)
  }

  async deleteUser(email) {
    return await this._api.server.deleteUser(this.id, email)
  }

  getFileUrl(path) {
    return this._api.server.getFileUrl(this.id, path)
  }

  async getFile(path = '', raw = false, allowMissing = false) {
    return await this._api.server.getFile(this.id, path, raw, allowMissing)
  }

  async fileExists(path) {
    return await this._api.server.fileExists(this.id, path)
  }

  async uploadFile(path, content, onUploadProgress, createOnly = false) {
    return await this._api.server.uploadFile(this.id, path, content, onUploadProgress, createOnly)
  }

  async createFolder(path) {
    return await this._api.server.createFolder(this.id, path)
  }

  async archiveFile(destination, files) {
    return await this._api.server.archiveFile(this.id, destination, files)
  }

  async extractFile(path, destination) {
    return await this._api.server.extractFile(this.id, path, destination)
  }

  async getBackups(){
    return await this._api.server.getBackups(this.id)
  }

  async createBackup(name){
    return await this._api.server.createBackup(this.id, name)
  }

  async deleteBackup(backupId){
    return await this._api.server.deleteBackup(this.id, backupId)
  }

  async restoreBackup(backupId){
    return await this._api.server.restoreBackup(this.id, backupId)
  }

  async getRestoreStatus() {
    return await this._api.server.getRestoreStatus(this.id)
  }

   getBackupUrl(backupId){
    return this._api.server.getBackupUrl(this.id, backupId)
  }

  async deleteFile(path) {
    return await this._api.server.deleteFile(this.id, path)
  }

  async getOAuthClients() {
    return await this._api.server.getOAuthClients(this.id)
  }

  async createOAuthClient(name, description) {
    return await this._api.server.createOAuthClient(this.id, name, description)
  }

  async deleteOAuthClient(clientId) {
    return await this._api.server.deleteOAuthClient(this.id, clientId)
  }

  closeSocket() {
    this._expectClose = true
    this._cleanup()
    if (this.readyState === WebSocket.CONNECTING || this.readyState === WebSocket.OPEN) {
      this._socket.addEventListener('close', () => this.emit('close'))
      this._socket.close()
    } else {
      this.emit('close')
    }
  }
}
