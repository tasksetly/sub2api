<template>
  <div class="flex items-start gap-4">
    <!-- Preview Box -->
    <div class="flex-shrink-0">
      <div
        class="flex items-center justify-center overflow-hidden rounded-xl border-2 border-dashed border-gray-300 bg-gray-50 dark:border-dark-600 dark:bg-dark-800"
        :class="[previewShapeClass, { 'border-solid': !!modelValue }]"
      >
        <!-- SVG mode: render inline -->
        <span
          v-if="mode === 'svg' && modelValue"
          class="text-gray-600 dark:text-gray-300 [&>svg]:h-full [&>svg]:w-full"
          :class="innerSizeClass"
          v-html="sanitizedValue"
        ></span>
        <!-- Image mode: show as img -->
        <img
          v-else-if="mode === 'image' && modelValue"
          :src="modelValue"
          alt=""
          class="h-full w-full object-contain"
        />
        <!-- Empty placeholder -->
        <svg
          v-else
          class="text-gray-400 dark:text-dark-500"
          :class="placeholderSizeClass"
          fill="none"
          viewBox="0 0 24 24"
          stroke="currentColor"
        >
          <path
            stroke-linecap="round"
            stroke-linejoin="round"
            stroke-width="1.5"
            d="M4 16l4.586-4.586a2 2 0 012.828 0L16 16m-2-2l1.586-1.586a2 2 0 012.828 0L20 14m-6-6h.01M6 20h12a2 2 0 002-2V6a2 2 0 00-2-2H6a2 2 0 00-2 2v12a2 2 0 002 2z"
          />
        </svg>
      </div>
    </div>

    <!-- Controls -->
    <div class="flex-1 space-y-2">
      <div class="flex items-center gap-2">
        <label
          class="btn btn-secondary btn-sm cursor-pointer"
          :class="{ 'pointer-events-none opacity-60': uploading }"
        >
          <input
            type="file"
            :accept="acceptTypes"
            class="hidden"
            :disabled="uploading"
            @change="handleUpload"
          />
          <Icon name="upload" size="sm" class="mr-1.5" :stroke-width="2" />
          {{ uploading ? t('common.uploading') : resolvedUploadLabel }}
        </label>
        <button
          v-if="modelValue"
          type="button"
          class="btn btn-secondary btn-sm text-red-600 hover:text-red-700 dark:text-red-400"
          @click="removeImage"
        >
          <Icon name="trash" size="sm" class="mr-1.5" :stroke-width="2" />
          {{ resolvedRemoveLabel }}
        </button>
      </div>
      <input
        v-if="allowUrl && mode === 'image'"
        type="text"
        class="input font-mono text-sm"
        :value="urlInputValue"
        :placeholder="urlPlaceholder || t('common.imageUrlPlaceholder')"
        @change="handleUrlInput"
      />
      <p v-if="hint" class="text-xs text-gray-500 dark:text-gray-400">{{ hint }}</p>
      <p v-if="error" class="text-xs text-red-500">{{ error }}</p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onBeforeUnmount } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { sanitizeSvg } from '@/utils/sanitize'
import { extractApiErrorMessage } from '@/utils/apiError'

const { t } = useI18n()

const props = withDefaults(defineProps<{
  modelValue: string
  mode?: 'image' | 'svg'
  size?: 'sm' | 'md'
  uploadLabel?: string
  removeLabel?: string
  hint?: string
  maxSize?: number // bytes
  previewShape?: 'square' | 'wide'
  /** 显示 URL 输入框，可直接填写图片地址 */
  allowUrl?: boolean
  urlPlaceholder?: string
  /** 提供时文件上传走该函数（如上传到对象存储）并回写返回的 URL，而不是转成 base64 */
  uploader?: (file: File) => Promise<string>
}>(), {
  mode: 'image',
  size: 'md',
  uploadLabel: '',
  removeLabel: '',
  hint: '',
  maxSize: 300 * 1024,
  previewShape: 'square',
  allowUrl: false,
  urlPlaceholder: '',
  uploader: undefined,
})

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const error = ref('')
const uploading = ref(false)
let reader: FileReader | null = null

// 旧数据可能是 base64，URL 框里不展示超长 data URI
const urlInputValue = computed(() =>
  props.modelValue && !props.modelValue.startsWith('data:') ? props.modelValue : ''
)

function handleUrlInput(event: Event) {
  const value = (event.target as HTMLInputElement).value.trim()
  error.value = ''
  if (!value) {
    if (urlInputValue.value) emit('update:modelValue', '')
    return
  }
  const isRelative = value.startsWith('/') && !value.startsWith('//')
  if (!isRelative && !/^https?:\/\/[^\s/]+/i.test(value)) {
    error.value = t('common.imageUrlInvalid')
    return
  }
  emit('update:modelValue', value)
}

onBeforeUnmount(() => reader?.abort())

function removeImage() {
  reader?.abort()
  emit('update:modelValue', '')
}

const resolvedUploadLabel = computed(() => props.uploadLabel || t('common.upload'))
const resolvedRemoveLabel = computed(() => props.removeLabel || t('common.remove'))

const acceptTypes = computed(() => props.mode === 'svg' ? '.svg' : 'image/*')

const sanitizedValue = computed(() =>
  props.mode === 'svg' ? sanitizeSvg(props.modelValue ?? '') : ''
)

const previewShapeClass = computed(() => props.previewShape === 'wide'
  ? (props.size === 'sm' ? 'h-14 w-28' : 'h-20 w-40')
  : (props.size === 'sm' ? 'h-14 w-14' : 'h-20 w-20'))
const innerSizeClass = computed(() => props.size === 'sm' ? 'h-7 w-7' : 'h-12 w-12')
const placeholderSizeClass = computed(() => props.size === 'sm' ? 'h-5 w-5' : 'h-8 w-8')

function handleUpload(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  error.value = ''

  if (!file) return
  reader?.abort()

  if (props.maxSize && file.size > props.maxSize) {
    error.value = t('common.fileTooLargeKb', {
      size: (file.size / 1024).toFixed(1),
      max: (props.maxSize / 1024).toFixed(0)
    })
    input.value = ''
    return
  }

  if (props.uploader && props.mode === 'image') {
    if (!file.type.startsWith('image/') && !file.name.toLowerCase().endsWith('.svg')) {
      error.value = t('common.selectImageFile')
      input.value = ''
      return
    }
    input.value = ''
    uploading.value = true
    props.uploader(file)
      .then((url) => emit('update:modelValue', url))
      .catch((err) => {
        error.value = extractApiErrorMessage(err, t('common.uploadFailed'))
      })
      .finally(() => {
        uploading.value = false
      })
    return
  }

  reader = new FileReader()
  if (props.mode === 'svg') {
    reader.onload = (e) => {
      const text = e.target?.result as string
      if (text) emit('update:modelValue', text.trim())
    }
    reader.readAsText(file)
  } else {
    if (!file.type.startsWith('image/') && !file.name.toLowerCase().endsWith('.svg')) {
      error.value = t('common.selectImageFile')
      input.value = ''
      return
    }
    reader.onload = (e) => {
      emit('update:modelValue', e.target?.result as string)
    }
    reader.readAsDataURL(file)
  }

  reader.onerror = () => {
    error.value = t('common.fileReadFailed')
  }
  input.value = ''
}
</script>
