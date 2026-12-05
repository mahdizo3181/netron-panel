import { Progress, Tooltip, Typography } from 'antd';
import { useTranslation } from 'react-i18next';

import { useCurrentAdmin } from '@/hooks/useCurrentAdmin';
import { SizeFormatter } from '@/utils';
import './AdminQuotaWidget.css';

interface AdminQuotaWidgetProps {
  collapsed?: boolean;
}

export default function AdminQuotaWidget({ collapsed = false }: AdminQuotaWidgetProps) {
  const { t } = useTranslation();
  const { admin, isOwner } = useCurrentAdmin();

  if (isOwner || !admin) return null;

  const limit = Number(admin.dataLimit || 0);
  const used = Math.max(0, Number(admin.usedBytes || 0));
  const hasLimit = limit > 0;
  const percent = hasLimit ? Math.min(100, Math.round((used / limit) * 100)) : 0;
  const usedLabel = SizeFormatter.sizeFormat(used);
  const limitLabel = hasLimit ? SizeFormatter.sizeFormat(limit) : t('pages.admins.unlimitedQuota');
  const text = `${usedLabel} / ${limitLabel}`;

  if (collapsed) {
    return (
      <Tooltip title={`${t('pages.clients.myQuotaUsage')}: ${text}`} placement="right">
        <div className="admin-quota-widget collapsed" aria-label={t('pages.clients.myQuotaUsage')}>
          <Progress
            type="circle"
            percent={hasLimit ? percent : 0}
            size={28}
            status={percent >= 100 ? 'exception' : 'normal'}
            format={() => (hasLimit ? `${percent}` : '∞')}
          />
        </div>
      </Tooltip>
    );
  }

  return (
    <div className="admin-quota-widget" aria-label={t('pages.clients.myQuotaUsage')}>
      <div className="admin-quota-head">
        <Typography.Text type="secondary">{t('pages.clients.myQuotaUsage')}</Typography.Text>
        <Typography.Text className="admin-quota-values" dir="ltr">
          {text}
        </Typography.Text>
      </div>
      {hasLimit ? (
        <Progress
          percent={percent}
          size="small"
          status={percent >= 100 ? 'exception' : 'active'}
          showInfo={false}
        />
      ) : (
        <Typography.Text type="secondary" className="admin-quota-unlimited-hint">
          {t('pages.admins.quotaUnlimitedHint')}
        </Typography.Text>
      )}
    </div>
  );
}
