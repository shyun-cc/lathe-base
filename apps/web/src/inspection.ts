import { ERR_CODE } from './generated/errorCodes.gen'

export const inspectionRoute = {
  path: '/biz-docs/equipment-inspections',
  api: '/api/platform/equipment-inspections',
  meta: { perm: 'equipment-inspection:view' },
  printPerm: 'equipment-inspection:print',
  scanPrefix: 'EI',
  reloadCode: ERR_CODE.INSPECTION_VERSION_CONFLICT,
} as const
