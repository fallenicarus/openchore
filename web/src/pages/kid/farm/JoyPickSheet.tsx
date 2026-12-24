// New pet rules: joy reached 100, so the kid picks one free gift from the
// ones a parent allows (docs/pets.md). Accessories and characters are picked
// here; a coat, a different animal or an own picture reuse the reward
// pickers. Joy goes back down once it's picked.
import { useState } from 'react';
import clsx from 'clsx';
import { useTranslation } from 'react-i18next';
import { errorText } from '../../../components/PinPad/errorText';
import { api } from '../../../api';
import { PET_CHARACTERS, characterPictureUrl, type Farm, type Pet, type PetJoyChoice, type PetJoyPick, type PetNewRules } from '../../../types';
import { Sheet } from '../Sheet';
import { FarmAnimal, petPicture } from './FarmAnimal';
import { PetLookSheet } from './PetLookSheet';
import { PictureSheet } from './PictureSheet';
import { itemLabel } from './petLook';
import { freeAccessories, isAccessoryChoice, joyChoices } from './petRules.data';
import k from '../kid.module.css';
import s from './petSheet.module.css';

const ICON: Record<PetJoyChoice, string> = {
  hats: '🎩', glasses: '🕶️', bandana: '🧣', flower_crown: '🌸', coat: '🎨', character: '🦄', animal: '🐾', picture: '🖼️',
};

interface JoyPickSheetProps {
  pet: Pet;
  farm: Farm | null;
  rules: PetNewRules;
  /** The gift was picked: refresh the farm. `kind` says how to react. */
  onPicked: (kind: 'accessory' | 'restyle' | 'new_animal' | 'character' | 'picture') => void | Promise<void>;
  /** Shows a refusal while the coat / animal / picture picker is open (it has no error line). */
  onError?: (message: string) => void;
  onClose: () => void;
}

export function JoyPickSheet({ pet, farm, rules, onPicked, onError, onClose }: JoyPickSheetProps) {
  const { t } = useTranslation();
  const [choice, setChoice] = useState<PetJoyChoice | null>(null);
  const [item, setItem] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const confirmLabel = t('kid.farm.joyPick.confirm');
  const lasts = rules.joy_item_days > 0
    ? t('kid.farm.joyPick.lasts', { count: rules.joy_item_days })
    : t('kid.farm.joyPick.forever');

  const send = async (pick: PetJoyPick) => {
    setBusy(true);
    setError(null);
    try {
      await api.pets.joyPick(pick);
      const kind = isAccessoryChoice(pick.choice) ? 'accessory'
        : pick.choice === 'coat' ? 'restyle' : pick.choice === 'animal' ? 'new_animal' : pick.choice;
      await onPicked(kind as Parameters<typeof onPicked>[0]);
    } catch (e) {
      const msg = errorText(e, t, t('kid.farm.saveFailed'));
      setError(msg || null);
      if (msg && (pick.choice === 'coat' || pick.choice === 'animal' || pick.choice === 'picture')) onError?.(msg);
    } finally {
      setBusy(false);
    }
  };

  const back = () => { setChoice(null); setItem(null); setError(null); };

  // A coat, a different animal or an own picture: the same pickers as the rewards.
  if (choice === 'coat' || choice === 'animal') {
    return (
      <PetLookSheet pet={pet} swap={choice === 'animal'} confirmLabel={confirmLabel} busy={busy}
        onConfirm={pick => send({ choice, species: choice === 'animal' ? pick.species : undefined, color: pick.color })}
        onClose={back} />
    );
  }
  if (choice === 'picture') {
    return <PictureSheet pet={pet} confirmLabel={confirmLabel} busy={busy} onConfirm={pick => send({ choice, image: pick.image })} onClose={back} />;
  }

  const backBtn = choice && (
    <button type="button" className={k.linkBtn} onClick={back}>{t('common.back')}</button>
  );

  return (
    <Sheet title={t('kid.farm.joyPick.title')} onClose={onClose} leading={backBtn} className={s.sheet}>
      <div className={s.pickPreview}>
        <FarmAnimal
          species={pet.species}
          color={pet.color}
          mood="happy"
          accessory={choice && isAccessoryChoice(choice) && item ? item : pet.accessory}
          {...(choice === 'character' && item ? { sprite: characterPictureUrl(item), spritePreview: true, spriteFrames: 6 } : petPicture(pet))}
          className={s.pickArt}
        />
        <p className={s.hint}>{choice ? t(`kid.farm.joyPick.choice.${choice}`) : t('kid.farm.joyPick.lead', { name: pet.name })}</p>
        <p className={s.expiry}>{lasts}</p>
      </div>

      {!choice && (
        <ul className={s.joyChoices}>
          {joyChoices(rules).map(c => {
            const none = isAccessoryChoice(c) && freeAccessories(c, farm, pet.items).length === 0;
            return (
              <li key={c}>
                <button type="button" className={s.joyChoice} disabled={none} onClick={() => { setChoice(c); setItem(null); }}>
                  <span className={s.joyChoiceIcon} aria-hidden="true">{ICON[c]}</span>
                  {t(`kid.farm.joyPick.choice.${c}`)}
                  {none && <span className={s.expiry}>{t('kid.farm.joyPick.haveAll')}</span>}
                </button>
              </li>
            );
          })}
        </ul>
      )}

      {choice && isAccessoryChoice(choice) && (
        <ul className={s.joyChoices} role="radiogroup" aria-label={t(`kid.farm.joyPick.choice.${choice}`)}>
          {freeAccessories(choice, farm, pet.items).map(it => (
            <li key={it}>
              <button type="button" role="radio" aria-checked={item === it}
                className={clsx(s.joyChoice, item === it && s.speciesOn)} onClick={() => setItem(it)}>
                <FarmAnimal species={pet.species} color={pet.color} mood="content" accessory={it} {...petPicture(pet)} className={s.joyChoiceArt} />
                {itemLabel(t, it)}
              </button>
            </li>
          ))}
        </ul>
      )}

      {choice === 'character' && (
        <ul className={s.joyChoices} role="radiogroup" aria-label={t('kid.farm.joyPick.choice.character')}>
          {PET_CHARACTERS.filter(c => !(pet.sprite && pet.character === c)).map(c => (
            <li key={c}>
              <button type="button" role="radio" aria-checked={item === c}
                className={clsx(s.joyChoice, item === c && s.speciesOn)} onClick={() => setItem(c)}>
                <FarmAnimal species={pet.species} mood="content" sprite={characterPictureUrl(c)} spritePreview spriteFrames={6} className={s.joyChoiceArt} />
                {t(`kid.farm.character.${c}`)}
              </button>
            </li>
          ))}
        </ul>
      )}

      {error && <p className={k.errorLine} role="alert">{error}</p>}
      {choice && (
        <div className={k.sheetActions}>
          <button type="button" className={k.primaryAction} disabled={!item || busy} onClick={() => item && send({ choice, item })}>
            {confirmLabel}
          </button>
        </div>
      )}
    </Sheet>
  );
}
