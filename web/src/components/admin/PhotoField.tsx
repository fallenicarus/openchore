import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, APIError } from '../../api';
import { useAuth } from '../../AuthContext';
import type { User } from '../../types';
import { Avatar, Icon, type PersonColor } from '../../design';
import Modal from '../Modal/Modal';
import { cropRect, moveCrop, MAX_ZOOM, PHOTO_SIDE, type Crop } from './crop';
import ui from './ui.module.css';
import styles from './PhotoField.module.css';

/** A person's photo on their form: add, change or remove. Saves on its own. */
export function PhotoField({ user, color, onChanged }: {
  user: User;
  color?: PersonColor;
  onChanged: (u: User) => void;
}) {
  const { t } = useTranslation();
  const { setUser } = useAuth();
  const input = useRef<HTMLInputElement>(null);
  const [file, setFile] = useState<File | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const apply = async (change: Promise<User>) => {
    setBusy(true);
    setError('');
    try {
      const updated = await change;
      setUser(updated); // only takes effect when it's the signed-in parent
      onChanged(updated);
      setFile(null);
    } catch (err) {
      setError(err instanceof APIError ? err.message : t('admin.usersTab.photoFailed'));
    }
    setBusy(false);
  };

  return (
    <div className={ui.field}>
      <span className={ui.label}>{t('admin.usersTab.fieldPhoto')}</span>
      <div className={styles.row}>
        <Avatar name={user.name} color={color} size="lg" src={user.photo_url || user.avatar_url || null} />
        <button type="button" className={ui.btnGhost} disabled={busy} onClick={() => input.current?.click()}>
          {user.photo_url ? t('admin.usersTab.photoChange') : t('admin.usersTab.photoAdd')}
        </button>
        {user.photo_url && (
          <button
            type="button"
            className={ui.btnGhost}
            disabled={busy}
            onClick={() => {
              if (confirm(t('admin.usersTab.photoConfirmRemove', { name: user.name }))) apply(api.users.removePhoto(user.id));
            }}
          >
            {t('admin.usersTab.photoRemove')}
          </button>
        )}
        <input
          ref={input}
          type="file"
          accept="image/*"
          hidden
          data-testid="photo-input"
          onChange={(e) => {
            setError('');
            setFile(e.target.files?.[0] ?? null);
            e.target.value = ''; // so the same file can be picked again
          }}
        />
      </div>
      <span className={ui.help}>{t('admin.usersTab.photoHelp')}</span>
      {error && !file && <p className={ui.msgError} role="alert">{error}</p>}
      {file && (
        <CropDialog file={file} busy={busy} error={error} onCancel={() => setFile(null)} onSave={(blob) => apply(api.users.setPhoto(user.id, blob))} />
      )}
    </div>
  );
}

/** Drag and zoom a picture inside a square, then save that square. */
function CropDialog({ file, busy, error, onCancel, onSave }: {
  file: File;
  busy: boolean;
  error: string;
  onCancel: () => void;
  onSave: (photo: Blob) => void;
}) {
  const { t } = useTranslation();
  const [url, setUrl] = useState('');
  const [img, setImg] = useState<HTMLImageElement | null>(null);
  const [unreadable, setUnreadable] = useState(false);
  const [crop, setCrop] = useState<Crop>({ cx: 0, cy: 0, zoom: 1 });
  const drag = useRef<{ id: number; x: number; y: number } | null>(null);

  useEffect(() => {
    const next = URL.createObjectURL(file);
    setUrl(next);
    setImg(null);
    setUnreadable(false);
    return () => URL.revokeObjectURL(next);
  }, [file]);

  const w = img?.naturalWidth ?? 0;
  const h = img?.naturalHeight ?? 0;
  const rect = img ? cropRect(w, h, crop) : null;
  const move = (dx: number, dy: number) => setCrop((c) => moveCrop(w, h, c, dx, dy));

  const save = () => {
    if (!img || !rect) return;
    const side = Math.max(1, Math.min(PHOTO_SIDE, Math.round(rect.side)));
    const canvas = document.createElement('canvas');
    canvas.width = canvas.height = side;
    const ctx = canvas.getContext('2d');
    if (!ctx) return setUnreadable(true);
    ctx.fillStyle = '#fff'; // JPEG has no transparency
    ctx.fillRect(0, 0, side, side);
    ctx.drawImage(img, rect.x, rect.y, rect.side, rect.side, 0, 0, side, side);
    canvas.toBlob((blob) => (blob ? onSave(blob) : setUnreadable(true)), 'image/jpeg', 0.85);
  };

  const keys: Record<string, [number, number]> = {
    ArrowLeft: [-0.05, 0], ArrowRight: [0.05, 0], ArrowUp: [0, -0.05], ArrowDown: [0, 0.05],
  };

  return (
    <Modal isOpen onClose={onCancel} title={t('admin.usersTab.photoCropTitle')} maxWidth="400px">
      <div
        className={styles.frame}
        tabIndex={0}
        role="group"
        aria-label={t('admin.usersTab.photoCropArea')}
        onKeyDown={(e) => {
          const step = keys[e.key];
          if (step && img) { e.preventDefault(); move(...step); }
        }}
        onPointerDown={(e) => {
          drag.current = { id: e.pointerId, x: e.clientX, y: e.clientY };
          e.currentTarget.setPointerCapture(e.pointerId);
        }}
        onPointerMove={(e) => {
          const from = drag.current;
          if (!from || from.id !== e.pointerId || !img) return;
          // Same space as clientX, even when the app is zoomed (uiScale.ts).
          const size = e.currentTarget.getBoundingClientRect().width || 1;
          drag.current = { id: from.id, x: e.clientX, y: e.clientY };
          // The picture follows the finger, so the square moves the other way.
          move((from.x - e.clientX) / size, (from.y - e.clientY) / size);
        }}
        onPointerUp={() => { drag.current = null; }}
        onPointerCancel={() => { drag.current = null; }}
      >
        {url && (
          <img
            src={url}
            alt=""
            draggable={false}
            onLoad={(e) => {
              const el = e.currentTarget;
              setImg(el);
              setCrop({ cx: el.naturalWidth / 2, cy: el.naturalHeight / 2, zoom: 1 });
            }}
            onError={() => setUnreadable(true)}
            style={rect ? {
              width: `${(w / rect.side) * 100}%`,
              left: `${(-rect.x / rect.side) * 100}%`,
              top: `${(-rect.y / rect.side) * 100}%`,
            } : { visibility: 'hidden' }}
          />
        )}
      </div>
      <label className={ui.field}>
        <span className={ui.label}>{t('admin.usersTab.photoZoom')}</span>
        <input
          type="range"
          min="1"
          max={MAX_ZOOM}
          step="0.01"
          value={crop.zoom}
          disabled={!img}
          onChange={(e) => setCrop((c) => ({ ...c, zoom: Number(e.target.value) }))}
        />
      </label>
      {(unreadable || error) && (
        <p className={ui.msgError} role="alert">{unreadable ? t('admin.usersTab.photoUnreadable') : error}</p>
      )}
      <div className={ui.actionsEnd}>
        <button type="button" className={ui.btnGhost} onClick={onCancel}>{t('admin.usersTab.cancelBtn')}</button>
        <button type="button" className={ui.btnPrimary} onClick={save} disabled={!img || busy || unreadable}>
          <Icon name="check" /> {t('admin.usersTab.photoSave')}
        </button>
      </div>
    </Modal>
  );
}
