import React, { useState } from 'react';
import { Avatar, blobFor, type AvatarSize } from '../../design';
import type { User } from '../../types';
import styles from './PersonAvatar.module.css';

/** A person's avatar: their photo when they have one, else their initial. */
export function PersonAvatar({ user, size = 'md', className }: { user: User; size?: AvatarSize; className?: string }) {
  const [broken, setBroken] = useState<string | null>(null);
  const avatar = <Avatar name={user.name} color={user.color} size={size} className={className} />;
  if (!user.avatar_url || broken === user.avatar_url) return avatar;
  return (
    <span className={styles.photo} style={{ '--blob': blobFor(user.name) } as React.CSSProperties}>
      {avatar}
      <img src={user.avatar_url} alt="" onError={() => setBroken(user.avatar_url)} />
    </span>
  );
}
