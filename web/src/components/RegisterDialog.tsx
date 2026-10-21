import { Check, Copy, Send } from 'lucide-react'
import { useState } from 'react'

import { useRegisterAccount, useRegisterOptions, useSendCredentials, type RegisterResult } from '@/api/chat'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'

const LANGUAGES = [
  { value: 'en', label: 'English' },
  { value: 'si', label: 'සිංහල' },
] as const

/** WhatsApp id to the number the apps sign in with: "94771234567" -> "0771234567" (mirrors the server). */
function localMobile(waId: string): string {
  const d = waId.replace(/^\+/, '').trim()
  return d.startsWith('94') && d.length === 11 ? `0${d.slice(2)}` : `+${d}`
}

/** WhatsApp profile name without emoji and symbols (mirrors the server's profileName). */
function cleanName(raw: string): string {
  return raw.replace(/[^\p{L}\p{M}\s.'-]/gu, '').replace(/\s+/g, ' ').trim()
}

/** Choice button group (product / language), styled like the call-status picker. */
function Choice<T extends string>({
  label,
  value,
  options,
  onChange,
}: {
  label: string
  value: T | ''
  options: readonly { value: T; label: string }[]
  onChange: (v: T) => void
}) {
  return (
    <div className="space-y-1.5">
      <p className="font-medium">{label}</p>
      <div role="radiogroup" aria-label={label} className="flex flex-wrap gap-2">
        {options.map((o) => (
          <button
            key={o.value}
            type="button"
            role="radio"
            aria-checked={value === o.value}
            onClick={() => onChange(o.value)}
            className={cn(
              'rounded-lg border px-3 py-2 font-medium transition-colors outline-none focus-visible:ring-3 focus-visible:ring-ring/50',
              value === o.value ? 'border-primary bg-primary/10 text-foreground' : 'border-input text-muted-foreground hover:bg-muted',
            )}
          >
            {o.label}
          </button>
        ))}
      </div>
    </div>
  )
}

function Field({ id, label, ...props }: { id: string; label: string } & React.ComponentProps<'input'>) {
  return (
    <div className="space-y-1.5">
      <label htmlFor={id} className="font-medium">
        {label}
      </label>
      <Input id={id} {...props} />
    </div>
  )
}

/**
 * Support-agent version of the bot's automatic trial registration: pick the product, register the
 * account right away, then copy the sign-in message or send it to the customer on WhatsApp.
 */
export default function RegisterDialog({
  conversationId,
  name: contactName,
  waId,
  product: chatProduct,
  windowOpen,
  open,
  onOpenChange,
}: {
  conversationId: number
  name: string
  waId: string
  product: string
  windowOpen: boolean
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const options = useRegisterOptions(open)
  const register = useRegisterAccount(conversationId)
  const sendCreds = useSendCredentials(conversationId)
  const [sentLater, setSentLater] = useState(false)
  const [product, setProduct] = useState(chatProduct)
  const [language, setLanguage] = useState<'en' | 'si'>('en')
  const [name, setName] = useState(() => cleanName(contactName))
  const [businessName, setBusinessName] = useState('')
  const [address, setAddress] = useState('')
  const [mobile, setMobile] = useState(() => localMobile(waId))
  const [result, setResult] = useState<RegisterResult | null>(null)
  const [copied, setCopied] = useState(false)

  const products = options.data ?? []
  const selected = products.some((p) => p.id === product) ? product : ''
  const needsAddress = selected === 'clinic'
  const canSubmit = selected && name.trim() && businessName.trim() && (!needsAddress || address.trim())

  const change = (o: boolean) => {
    if (!o) {
      setResult(null)
      setCopied(false)
      setSentLater(false)
      register.reset()
      sendCreds.reset()
    }
    onOpenChange(o)
  }

  const submit = (send: boolean) => {
    if (!canSubmit) return
    register.mutate(
      { product: selected, language, name, businessName, address, mobile: mobile.trim(), send },
      { onSuccess: setResult },
    )
  }

  const sendNow = () => {
    if (result) sendCreds.mutate({ message: result.message, password: result.password }, { onSuccess: () => setSentLater(true) })
  }

  const copy = async () => {
    if (!result) return
    try {
      await navigator.clipboard.writeText(result.message)
      setCopied(true)
    } catch {
      // clipboard blocked: the text stays selectable in the box
    }
  }

  return (
    <Dialog open={open} onOpenChange={change}>
      <DialogContent className="overflow-y-auto">
        <div className="space-y-1">
          <DialogTitle>Register account</DialogTitle>
          <DialogDescription>
            {result
              ? 'Account ready. Copy the sign-in message or send it to the customer.'
              : `Create a free trial account for ${contactName || `+${waId}`}, the same as automatic registration.`}
          </DialogDescription>
        </div>

        {result ? (
          <>
            <p className="text-xs text-muted-foreground">
              {result.created
                ? 'New account created.'
                : 'This number already had an account; the message has a new sign-in link.'}
            </p>
            <textarea
              readOnly
              value={result.message}
              onFocus={(e) => e.currentTarget.select()}
              className="min-h-52 w-full rounded-lg border border-input bg-muted/40 p-2.5 text-sm whitespace-pre-wrap outline-none"
            />
            {(result.sent || sentLater) && <p className="text-xs text-emerald-700 dark:text-emerald-400">Sent to the customer on WhatsApp.</p>}
            {result.sendError && !sentLater && <p className="text-xs text-destructive">{result.sendError}</p>}
            {sendCreds.isError && <p className="text-xs text-destructive">Could not send on WhatsApp. Try again or copy it.</p>}
            <DialogFooter>
              <Button type="button" variant="outline" onClick={copy}>
                {copied ? <Check className="size-4" /> : <Copy className="size-4" />}
                {copied ? 'Copied' : 'Copy'}
              </Button>
              {!result.sent && !sentLater && (
                <Button
                  type="button"
                  disabled={!windowOpen || sendCreds.isPending}
                  title={windowOpen ? undefined : 'The 24h window is closed; copy and send it another way'}
                  onClick={sendNow}
                >
                  <Send className="size-4" />
                  Send on WhatsApp
                </Button>
              )}
              <Button type="button" onClick={() => change(false)}>
                Done
              </Button>
            </DialogFooter>
          </>
        ) : (
          <>
            {options.isPending ? (
              <p className="text-muted-foreground">Loading options…</p>
            ) : products.length === 0 ? (
              <p className="text-destructive">No product is set up for registration on the server.</p>
            ) : (
              <Choice
                label="Register for"
                value={selected}
                options={products.map((p) => ({ value: p.id, label: p.label }))}
                onChange={setProduct}
              />
            )}
            <Choice label="Message language" value={language} options={LANGUAGES} onChange={setLanguage} />
            <Field id="reg-name" label="Owner name" value={name} onChange={(e) => setName(e.target.value)} />
            <Field
              id="reg-business"
              label={selected === 'clinic' ? 'Clinic name' : 'Shop name'}
              value={businessName}
              onChange={(e) => setBusinessName(e.target.value)}
            />
            {needsAddress && (
              <Field id="reg-address" label="Town or city" value={address} onChange={(e) => setAddress(e.target.value)} />
            )}
            <Field
              id="reg-mobile"
              label="Sign-in mobile"
              placeholder="07X XXX XXXX"
              value={mobile}
              onChange={(e) => setMobile(e.target.value)}
            />
            {register.isError && (
              <p className="text-xs text-destructive">
                {register.error instanceof Error ? register.error.message : 'Could not register. Try again.'}
              </p>
            )}
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => change(false)}>
                Cancel
              </Button>
              <Button type="button" variant="outline" disabled={!canSubmit || register.isPending} onClick={() => submit(false)}>
                {register.isPending ? 'Registering…' : 'Register'}
              </Button>
              <Button
                type="button"
                disabled={!canSubmit || register.isPending || !windowOpen}
                title={windowOpen ? undefined : 'The 24h window is closed'}
                onClick={() => submit(true)}
              >
                <Send className="size-4" />
                Register and send
              </Button>
            </DialogFooter>
          </>
        )}
      </DialogContent>
    </Dialog>
  )
}
