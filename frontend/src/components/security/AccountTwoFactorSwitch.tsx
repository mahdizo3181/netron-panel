import { useCallback, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Switch, message } from 'antd';
import { useQueryClient } from '@tanstack/react-query';

import { keys } from '@/api/queryKeys';
import { HttpUtil, RandomUtil } from '@/utils';
import TwoFactorModal from '@/pages/settings/TwoFactorModal';

interface AccountTwoFactorSwitchProps {
  enabled: boolean;
  onChanged?: (enabled: boolean) => void;
}

type TfaType = 'set' | 'confirm';

interface TfaState {
  open: boolean;
  title: string;
  description: string;
  token: string;
  type: TfaType;
  pendingToken: string;
}

const TFA_INITIAL: TfaState = {
  open: false,
  title: '',
  description: '',
  token: '',
  type: 'set',
  pendingToken: '',
};

export default function AccountTwoFactorSwitch({
  enabled,
  onChanged,
}: AccountTwoFactorSwitchProps) {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const [messageApi, messageContextHolder] = message.useMessage();
  const [tfa, setTfa] = useState<TfaState>(TFA_INITIAL);
  const [busy, setBusy] = useState(false);

  const refresh = useCallback(async () => {
    await queryClient.invalidateQueries({ queryKey: keys.admins.current() });
  }, [queryClient]);

  const toggle = useCallback(() => {
    if (!enabled) {
      const newToken = RandomUtil.randomBase32String();
      setTfa({
        open: true,
        title: t('pages.settings.security.twoFactorModalSetTitle'),
        description: '',
        token: newToken,
        type: 'set',
        pendingToken: newToken,
      });
      return;
    }
    setTfa({
      open: true,
      title: t('pages.settings.security.twoFactorModalDeleteTitle'),
      description: t('pages.settings.security.twoFactorModalRemoveStep'),
      token: '',
      type: 'confirm',
      pendingToken: '',
    });
  }, [enabled, t]);

  const onConfirm = useCallback(
    async (ok: boolean, code?: string) => {
      if (!ok) {
        setTfa(TFA_INITIAL);
        return;
      }
      setBusy(true);
      try {
        if (tfa.type === 'set') {
          const msg = await HttpUtil.post('/panel/api/admins/current/twoFactor/enable', {
            token: tfa.pendingToken,
            code: code || '',
          });
          if (msg.success) {
            messageApi.success(t('pages.settings.security.twoFactorModalSetSuccess'));
            onChanged?.(true);
            await refresh();
          }
        } else {
          const msg = await HttpUtil.post('/panel/api/admins/current/twoFactor/disable', {
            code: code || '',
          });
          if (msg.success) {
            messageApi.success(t('pages.settings.security.twoFactorModalDeleteSuccess'));
            onChanged?.(false);
            await refresh();
          }
        }
      } finally {
        setBusy(false);
        setTfa(TFA_INITIAL);
      }
    },
    [messageApi, onChanged, refresh, t, tfa.pendingToken, tfa.type],
  );

  return (
    <>
      {messageContextHolder}
      <Switch
        checked={enabled}
        loading={busy}
        onClick={toggle}
        aria-label={t('pages.settings.security.twoFactorEnable')}
      />
      <TwoFactorModal
        open={tfa.open}
        title={tfa.title}
        description={tfa.description}
        token={tfa.token}
        type={tfa.type}
        onConfirm={onConfirm}
        onOpenChange={(open) => {
          if (!open) setTfa(TFA_INITIAL);
        }}
      />
    </>
  );
}
