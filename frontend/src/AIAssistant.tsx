import { useEffect, useRef, useState } from 'react'
import { CircleAlert, Plug, PlugZap, Send, Square, X } from 'lucide-react'
import { api, type AIConversation, type AIOverview, type AIChatResponse } from './api'

export function AIAssistantPage() {
  const [overview, setOverview] = useState<AIOverview | null>(null)
  const [baseUrl, setBaseUrl] = useState('http://127.0.0.1:4096/v1')
  const [model, setModel] = useState('')
  const [message, setMessage] = useState('')
  const [conversationId, setConversationId] = useState('')
  const [messages, setMessages] = useState<{ role: 'user' | 'assistant'; text?: string; response?: AIChatResponse }[]>([])
  const [processing, setProcessing] = useState(false)
  const [error, setError] = useState('')
  const endRef = useRef<HTMLDivElement>(null)

  const refresh = async () => {
    try { setOverview(await api.ai()) } catch { setError('No se pudo consultar el proveedor de IA.') }
  }

  useEffect(() => { void refresh() }, [])
  useEffect(() => { endRef.current?.scrollIntoView({ behavior: 'smooth' }) }, [messages, processing])

  const configure = async (enabled: boolean) => {
    setError('')
    try {
      await api.aiConfig(enabled, enabled ? baseUrl : '', model)
      await refresh()
    } catch (err) { setError(err instanceof Error ? err.message : 'No se pudo configurar el proveedor.') }
  }

  const send = async () => {
    const text = message.trim()
    if (!text || processing) return
    setError('')
    setProcessing(true)
    setMessages((current) => [...current, { role: 'user', text }])
    setMessage('')
    try {
      const result = await api.aiChat(text, conversationId)
      setConversationId(result.conversationId)
      setMessages((current) => [...current, { role: 'assistant', response: result.response }])
    } catch (err) {
      setError(err instanceof Error ? err.message : 'La consulta no pudo completarse.')
    } finally { setProcessing(false); void refresh() }
  }

  const cancel = async () => {
    if (!conversationId) { setProcessing(false); return }
    try { await api.aiCancel(conversationId); setProcessing(false); setError('Consulta cancelada.') } catch { setProcessing(false) }
  }

  const loadConversation = (conversation: AIConversation) => {
    setConversationId(conversation.id)
    setMessages(conversation.messages.map((item) => item.role === 'user'
      ? { role: 'user', text: item.content }
      : { role: 'assistant', response: item.response }))
  }

  const status = overview?.status
  const connected = status?.available === true

  return <>
    <header className="page-header">
      <div><span className="eyebrow">Agente local</span><h1>Asistente IA</h1><p>Consultas sobre el estado del servidor sin autoridad de ejecución.</p></div>
      <span className={`status-pill ${connected ? 'active' : 'inactive'}`}><i />{connected ? 'OpenCode disponible' : 'Proveedor no disponible'}</span>
    </header>

    <section className="ai-layout">
      <aside className="panel ai-config">
        <div className="assistant-mark"><PlugZap size={22} /></div>
        <h2>Proveedor</h2>
        <p>{status?.message ?? 'Sin proveedor configurado.'}</p>
        <label htmlFor="ai-base-url">OpenCode / endpoint compatible</label>
        <input id="ai-base-url" className="text-input" type="url" value={baseUrl} onChange={(event) => setBaseUrl(event.target.value)} placeholder="http://127.0.0.1:4096/v1" autoComplete="off" spellCheck={false} />
        <label htmlFor="ai-model">Modelo opcional</label>
        <input id="ai-model" className="text-input" value={model} onChange={(event) => setModel(event.target.value)} placeholder="Dejar vacío para el predeterminado" autoComplete="off" spellCheck={false} />
        <div className="ai-config-actions">
          <button className="primary-button" onClick={() => void configure(true)} disabled={!baseUrl.trim()}><Plug size={16} />Conectar</button>
          <button className="secondary-button" onClick={() => void configure(false)}><X size={16} />Desconectar</button>
        </div>
        <div className="context-notice"><CircleAlert size={16} /><span>Solo se envía el resumen mínimo del último diagnóstico, si existe. No se envían secretos ni resultados de ejecución.</span></div>
      </aside>

      <section className="panel ai-chat">
        <div className="chat-heading"><div><span className="eyebrow">Conversación</span><h2>{conversationId ? 'Seguimiento activo' : 'Nueva consulta'}</h2></div>{overview?.conversations?.length ? <select aria-label="Historial local" onChange={(event) => { const item = overview.conversations.find((entry) => entry.id === event.target.value); if (item) loadConversation(item) }}><option value="">Historial local</option>{overview.conversations.map((item) => <option key={item.id} value={item.id}>{item.id}</option>)}</select> : null}</div>
        <div className="chat-messages" aria-live="polite">
          {messages.length === 0 && <div className="chat-empty"><p>Pregunta por el diagnóstico, el estado del sistema o una solución segura.</p><small>La IA no puede ejecutar operaciones.</small></div>}
          {messages.map((item, index) => item.role === 'user' ? <article className="chat-message chat-user" key={index}>{item.text}</article> : <article className="chat-message chat-assistant" key={index}><AIResponse response={item.response} /></article>)}
          {processing && <article className="chat-message chat-processing">Procesando…</article>}
          <div ref={endRef} />
        </div>
        {error && <div className="ai-error"><CircleAlert size={16} />{error}</div>}
        <div className="chat-composer">
          <input name="ai-message" value={message} maxLength={4000} disabled={processing} onChange={(event) => setMessage(event.target.value)} onKeyDown={(event) => { if (event.key === 'Enter' && !event.shiftKey) { event.preventDefault(); void send() } }} placeholder="Pregunta sobre el último diagnóstico…" aria-label="Mensaje al asistente" aria-invalid={error ? 'true' : 'false'} />
          {processing ? <button className="secondary-button" onClick={() => void cancel()}><Square size={15} />Cancelar</button> : <button className="primary-button" onClick={() => void send()} disabled={!message.trim()}><Send size={15} />Enviar</button>}
        </div>
      </section>
    </section>
  </>
}

function AIResponse({ response }: { response?: AIChatResponse }) {
  if (!response) return null
  return <>
    <h3>{response.summary}</h3>
    {(response.facts?.length ?? 0) > 0 && <section><h4>Hechos comprobados</h4><ul>{(response.facts ?? []).map((item, index) => <li key={index}>{item}</li>)}</ul></section>}
    {(response.hypotheses?.length ?? 0) > 0 && <section><h4>Hipótesis</h4><ul>{(response.hypotheses ?? []).map((item, index) => <li key={index}>{item}</li>)}</ul></section>}
    {(response.recommendations?.length ?? 0) > 0 && <section><h4>Recomendaciones propuestas</h4><ol>{(response.recommendations ?? []).map((item, index) => <li key={index}>{item}</li>)}</ol></section>}
    {(response.commands?.length ?? 0) > 0 && <section><h4>Comandos sugeridos — no ejecutados</h4>{(response.commands ?? []).map((item, index) => <div className="ai-command" key={index}><code>{item.command}</code><p>{item.effect}</p><small>Riesgo: {item.risk}</small></div>)}</section>}
  </>
}
