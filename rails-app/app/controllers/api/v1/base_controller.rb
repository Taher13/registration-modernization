module Api
  module V1
    class BaseController < ApplicationController
      before_action :authenticate!

      rescue_from ActiveRecord::RecordNotFound do
        render json: { error: "not found" }, status: :not_found
      end

      rescue_from Jurisdictions::UnsupportedJurisdiction do |e|
        render json: { error: e.message }, status: :unprocessable_entity
      end

      private

      attr_reader :current_user

      def authenticate!
        token = request.authorization.to_s.delete_prefix("Bearer ").strip
        @current_user = User.authenticate(token)
        render json: { error: "unauthorized" }, status: :unauthorized unless @current_user
      end

      def region_deals
        current_user.dealer_region.deals
      end

      def find_deal!
        region_deals.includes(:buyer, :co_owners).find_by!(deal_number: params[:deal_id] || params[:id])
      end
    end
  end
end
