import crypto from 'node:crypto';

const KEY = process.env.PIXOCIAL_KEY || 'jluo54itjiydgddutdd576vw';
const SECRET = process.env.PIXOCIAL_SECRET || 'wdxt0s2jgacgc6b1f6ta97z7vuvplbs4';
const BEAUTY_KEY = process.env.BEAUTY_KEY || 'gfuqsdynoz6de0sk6ilw36g8';
const BEAUTY_SECRET = process.env.BEAUTY_SECRET || 'ld4z4jw21k6vydy3aw2edm0uqvogzzy2';
const CHARS = '1234567890qwertyuiopasdfghjklzxcvbnmQWERTYUIOPASDFGHJKLZXCVBNM-_+';
const LAB_BASE = 'https://v2.lab.pixocial.com';
const API_BASE = 'https://api.lab.pixocial.com';
const EFFECTS_BASE = 'https://effects.pixocial.com';
const VIDEO_BASE = 'https://newbeee-api.beautyplus.com';
const GATEWAY_BASE = 'https://sg.api.beautyplus.com';

const sign = (ts, nonce, key = KEY, secret = SECRET) => {
  const hmac = crypto.createHmac('sha256', secret);
  hmac.update(`app_key=${key}&timestamp=${ts}&nonce=${nonce}`, 'utf-8');
  return encodeURIComponent(hmac.digest('base64').replace(/\n/g, ''));
};

const getHeaders = (key = KEY, secret = SECRET) => {
  const ts = Math.floor(Date.now() / 1000);
  const nonce = Array.from({ length: 8 }, () => CHARS[Math.floor(Math.random() * CHARS.length)]).join('');
  return {
    'User-Agent': 'Mozilla/5.0',
    'Content-Type': 'application/json',
    'X-App-Key': key,
    'X-Nonce': nonce,
    'X-Timestamp': String(ts),
    'X-Sign': sign(ts, nonce, key, secret),
    'X-App-Id': '104',
    'X-Gid': '1040001'
  };
};

const toMedia = img => ({
  media_data: img,
  media_profiles: {
    media_data_type: img.startsWith('http') ? 'url' : 'jpg'
  }
});

const postJson = async (url, payload, key = KEY, secret = SECRET) => {
  const res = await fetch(url, {
    method: 'POST',
    headers: getHeaders(key, secret),
    body: JSON.stringify(payload)
  });
  return res.json();
};

export const query = async (msgId) => {
  const res = await fetch(`${LAB_BASE}/v1/query?msg_id=${encodeURIComponent(msgId)}`, {
    headers: getHeaders()
  });
  return res.json();
};

export const enhance = async (image, options = {}) => postJson(`${LAB_BASE}/v3/bp/image_restoration_ai`, {
  parameter: options.plus
    ? { image_hd_plus: { scene: 3, width: options.width || 0, height: options.height || 0 } }
    : { image_hd: { scene: 2, width: options.width || 0, height: options.height || 0 } },
  media_info_list: [toMedia(image)]
});

export const colorize = async (image) => postJson(`${LAB_BASE}/v1/bp/sd_colorization`, {
  parameter: { prompt: '', style: 'colorization', rsp_media_type: 'jpg' },
  media_info_list: [toMedia(image)]
});

export const cartoon = async (image, style = 'anime') => postJson(`${LAB_BASE}/v1/bp/sd_colorization`, {
  parameter: { prompt: `${style} style portrait`, style, rsp_media_type: 'jpg' },
  media_info_list: [toMedia(image)]
});

export const humanMask = async (image) => postJson(`${API_BASE}/v3/humanmask`, {
  parameter: { type: 'human_mask' },
  media_info_list: [toMedia(image)]
});

export const makeupTransfer = async (image, styleImage) => postJson(`${LAB_BASE}/v1/bp/aimakeuptransfer`, {
  parameter: { style: 'natural' },
  media_info_list: [toMedia(image), toMedia(styleImage)]
});

export const beautyShape = async (imageUrl, effects = [{ type: 'slim', value: 0.5 }]) => postJson(
  `${EFFECTS_BASE}/api/v2/image/beauty-shape/tasks`,
  { imageUrl, effects, statisticName: 'beauty_shape' },
  BEAUTY_KEY,
  BEAUTY_SECRET
);

export const queryBeautyShape = async (taskId) => {
  const res = await fetch(`${EFFECTS_BASE}/api/v2/image/beauty-shape/tasks/${encodeURIComponent(taskId)}`, {
    headers: getHeaders(BEAUTY_KEY, BEAUTY_SECRET)
  });
  return res.json();
};

export const repairVideo = async (videoUrl, options = {}) => postJson(`${VIDEO_BASE}/api/v1/ai/generatev2`, {
  type: 11,
  module: 2,
  parameter: {
    video_hd: { scene: options.scene || 1, quality: options.quality || 2 }
  },
  msg_id: crypto.randomUUID(),
  urls: [videoUrl]
});

export const queryVideo = async (idList) => {
  const ids = Array.isArray(idList) ? idList.join(',') : idList;
  const res = await fetch(`${VIDEO_BASE}/api/v1/ai/history?type=11&module=2&msg_id=${encodeURIComponent(ids)}`, {
    headers: getHeaders()
  });
  return res.json();
};

export const getStatus = async (softId = 104, appVer = '7.50.0') => {
  const res = await fetch(`${GATEWAY_BASE}/extra/pre_verify.json?soft_id=${softId}&app_ver=${appVer}`);
  const data = await res.json();
  if (data.code !== '0') throw new Error(data.msg || 'Service unavailable');
  return data.data;
};

export default {
  query,
  enhance,
  colorize,
  cartoon,
  humanMask,
  makeupTransfer,
  beautyShape,
  queryBeautyShape,
  repairVideo,
  queryVideo,
  getStatus
};