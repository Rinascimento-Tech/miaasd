import { apiFetch } from './api'

export interface WhatsAppTemplates {
  club_name: string
  default_country_code: string
  medical_body: string
  fee_body: string
  convocation_body: string
  enrollment_body: string
  cloud_api_enabled: boolean
}

export const DEFAULT_WHATSAPP_TEMPLATES: WhatsAppTemplates = {
  club_name: '',
  default_country_code: '39',
  medical_body:
    'Ciao {{athlete_name}}, ti ricordiamo da {{club_name}} che il certificato medico sportivo scade il {{expires_at}}. Ti preghiamo di consegnare il rinnovo in segreteria.',
  fee_body:
    'Ciao {{athlete_name}}, da {{club_name}} ti ricordiamo la quota "{{order_title}}" di {{amount}} (scadenza {{due_date}}). Per informazioni scrivici pure qui!',
  convocation_body:
    'Ciao {{athlete_name}}, sei convocato per "{{event_title}}" il {{event_date}} presso {{event_location}} ({{club_name}}). Conferma la tua presenza!',
  enrollment_body:
    "Ciao! Ecco il link per completare l'iscrizione a {{club_name}} ({{form_title}}): {{enroll_url}}",
  cloud_api_enabled: false,
}

export function normalizePhoneDigits(raw: string, defaultCountryCode = '39'): string {
  const trimmed = (raw || '').trim()
  if (!trimmed) return ''
  const cc = (defaultCountryCode || '39').replace(/\D/g, '') || '39'
  const hasPlus = trimmed.startsWith('+')
  let digits = trimmed.replace(/\D/g, '')
  if (!digits) return ''

  if (hasPlus) {
    // Explicit international prefix
  } else if (digits.startsWith('00') && digits.length > 4) {
    digits = digits.slice(2)
  } else if (digits.length >= 11 && digits.startsWith(cc)) {
    // Already includes country code (avoids stripping 10-digit Italian 393... mobile numbers)
  } else {
    if (cc !== '39' && digits.startsWith('0')) {
      digits = digits.slice(1)
    }
    digits = cc + digits
  }

  if (digits.length < 7 || digits.length > 15) return ''
  return digits
}

export function renderWhatsAppTemplate(tpl: string, vars: Record<string, string>): string {
  let out = tpl || ''
  for (const [k, v] of Object.entries(vars)) {
    out = out.split(`{{${k}}}`).join(v ?? '')
  }
  return out
}

export function buildWaMeUrl(phone: string, message: string, defaultCountryCode = '39'): string | null {
  const digits = normalizePhoneDigits(phone, defaultCountryCode)
  if (!digits) return null
  const text = (message || '').trim()
  if (!text) return `https://wa.me/${digits}`
  return `https://wa.me/${digits}?text=${encodeURIComponent(text)}`
}

export function buildWaMeShareUrl(message: string): string {
  const text = (message || '').trim()
  if (!text) return 'https://wa.me/'
  return `https://wa.me/?text=${encodeURIComponent(text)}`
}

export async function fetchWhatsAppTemplates(): Promise<WhatsAppTemplates> {
  try {
    const data = await apiFetch<WhatsAppTemplates>('/api/notifications/whatsapp/templates')
    return { ...DEFAULT_WHATSAPP_TEMPLATES, ...data }
  } catch {
    return DEFAULT_WHATSAPP_TEMPLATES
  }
}
