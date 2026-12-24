import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { registerPinPrompt, type PinChallenge } from '../../api';
import { Sheet } from '../../pages/kid/Sheet';
import PinPad from './PinPad';

/**
 * Asks for a kid's PIN whenever the server wants it for something they just
 * did, then lets that one request through. Mount it once per screen, inside
 * the person's SkinScope and after its other sheets.
 */
export function PinGate() {
  const { t } = useTranslation();
  const [ask, setAsk] = useState<PinChallenge | null>(null);
  const [error, setError] = useState('');
  const askRef = useRef<PinChallenge | null>(null);

  useEffect(() => {
    const open = (c: PinChallenge) => {
      // One at a time: a second request while the pad is up isn't sent.
      if (askRef.current) { c.cancel(); return; }
      askRef.current = c;
      setError('');
      setAsk(c);
    };
    const unregister = registerPinPrompt(open);
    return () => {
      unregister();
      askRef.current?.cancel();
      askRef.current = null;
    };
  }, []);

  const close = () => {
    askRef.current = null;
    setAsk(null);
  };

  if (!ask) return null;

  const submit = async (pin: string) => {
    setError(''); // so a second wrong PIN still resets the pad
    const wrong = await ask.attempt(pin);
    if (askRef.current !== ask) return; // closed meanwhile
    if (wrong) setError(t('profile.incorrectPin'));
    else close();
  };

  return (
    <Sheet title={t('profile.enterPin')} onClose={() => { ask.cancel(); close(); }}>
      <PinPad
        error={error}
        length={ask.length}
        pictures={ask.pictures}
        onSubmit={submit}
      />
    </Sheet>
  );
}
